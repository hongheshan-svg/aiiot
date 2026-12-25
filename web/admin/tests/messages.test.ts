import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, test } from 'vitest'
import { messages } from '../src/i18n'
import { navigation } from '../src/lib/nav'

function flatten(value: object, prefix = ''): Record<string, string> {
  return Object.entries(value).reduce<Record<string, string>>((all, [key, child]) => {
    const path = prefix ? `${prefix}.${key}` : key
    return typeof child === 'string' ? { ...all, [path]: child } : { ...all, ...flatten(child, path) }
  }, {})
}

const zh = flatten(messages['zh-CN'])
const en = flatten(messages.en)
const placeholders = (text: string) => [...new Set(text.match(/\{\w+\}/g) ?? [])].sort()

function sources(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name)
    if (entry.isDirectory()) return ['locales', 'fake'].includes(entry.name) ? [] : sources(path)
    return /\.(ts|vue)$/.test(entry.name) ? [path] : []
  })
}
const files = sources(join(import.meta.dirname, '../src'))

describe('message catalogues', () => {
  test('have the same keys', () => {
    expect(Object.keys(en).sort()).toEqual(Object.keys(zh).sort())
  })

  test('use the same placeholders', () => {
    for (const key of Object.keys(zh)) expect(placeholders(en[key]!), key).toEqual(placeholders(zh[key]!))
  })

  test('contain every key written out in the source', () => {
    const missing = files.flatMap((file) =>
      [...readFileSync(file, 'utf8').matchAll(/\bt\('([\w.-]+)'/g)].map((m) => m[1]!).filter((key) => !(key in zh)),
    )
    expect(missing).toEqual([])
  })

  test('name every platform menu entry and placeholder page', () => {
    for (const item of navigation.flatMap((g) => g.items)) {
      expect(zh).toHaveProperty([`nav.${item.id}`])
      if (!item.built) expect(zh).toHaveProperty([`placeholder.${item.id}`])
    }
  })

  test('are the only place with user-facing Chinese', () => {
    // The white-label placeholder brand and the languages' own names are data.
    const allowed = /name="小伴"|label: '简体中文'/g
    // A product line's messages.ts is a catalogue too.
    const offenders = files.filter((file) => !file.endsWith('messages.ts')).filter((file) => /[一-鿿]/.test(readFileSync(file, 'utf8').replace(allowed, '')))
    expect(offenders).toEqual([])
  })
})
