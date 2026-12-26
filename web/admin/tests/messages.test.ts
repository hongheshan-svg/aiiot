import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, test } from 'vitest'
import { createI18n } from 'vue-i18n'
import { messages } from '../src/i18n'
import adminEn from '../src/i18n/locales/admin.en'
import adminZh from '../src/i18n/locales/admin.zh-CN'
import fwEn from '../src/i18n/locales/firmware.en'
import fwZh from '../src/i18n/locales/firmware.zh-CN'
import msgEn from '../src/i18n/locales/stream.en'
import msgZh from '../src/i18n/locales/stream.zh-CN'
import wkEn from '../src/i18n/locales/wake.en'
import wkZh from '../src/i18n/locales/wake.zh-CN'
import { navigation } from '../src/lib/nav'

function flatten(value: object, prefix = ''): Record<string, string> {
  return Object.entries(value).reduce<Record<string, string>>((all, [key, child]) => {
    const path = prefix ? `${prefix}.${key}` : key
    return typeof child === 'string' ? { ...all, [path]: child } : { ...all, ...flatten(child, path) }
  }, {})
}

// The administration pages load their words with themselves, under `adm`.
const zh = flatten({ ...messages['zh-CN'], adm: adminZh, fw: fwZh, msg: msgZh, wk: wkZh })
const en = flatten({ ...messages.en, adm: adminEn, fw: fwEn, msg: msgEn, wk: wkEn })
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

  test('name every platform menu entry', () => {
    for (const item of navigation.flatMap((g) => g.items)) {
      expect(zh).toHaveProperty([`nav.${item.id}`])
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

// A message is a little language of its own: a bare "@" or "{" breaks the page
// that shows it, and only when it is shown.
test('every message compiles in both languages', () => {
  for (const [locale, catalogue] of [['zh-CN', zh], ['en', en]] as const) {
    const i18n = createI18n({ legacy: false, locale: 'x', messages: { x: {} } })
    for (const [key, text] of Object.entries(catalogue)) {
      i18n.global.setLocaleMessage('x', { m: text })
      expect(() => i18n.global.t('m', {}), `${locale} ${key}`).not.toThrow()
    }
  }
})
