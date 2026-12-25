import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { beforeEach, describe, expect, test } from 'vitest'
import { requestContext } from '../src/api/context'
import { seed } from '../src/api/fake/seed'
import { setScenario } from '../src/api/fake/scenario'
import { createFakeServices } from '../src/api/fake/services'
import type { CategoryInfo, Product } from '../src/api/types'
import { dashboardFigures, lineColumns } from '../src/derive/model'
import { messages } from '../src/i18n'
import { generic, menuFor, moduleFor, resolveLines, workspaces } from '../src/workspaces/registry'
import type { ListContext, Workspace } from '../src/workspaces/types'

const info = (key: string, more: Partial<CategoryInfo> = {}): CategoryInfo => ({
  key, name: `Name of ${key}`, icon: 'bulb', tone: 'green', capabilities: ['telemetry'], provisioning: ['pre_registered'], ...more,
})

const lookup = (path: string, locale: 'zh-CN' | 'en') =>
  path.split('.').reduce<unknown>((at, key) => (at as Record<string, unknown> | undefined)?.[key], messages[locale])

/** Everything the shell and the shared pages ask a module's words for. */
function wordsOf(w: Workspace): string[] {
  const own = ['name', 'device', 'devices', ...w.menu.map((e) => `menu.${e.id}`)]
  const unbuilt = w.menu.filter((e) => !e.page && !['dashboard', 'devices', 'products'].includes(e.id)).map((e) => `placeholder.${e.id}`)
  const categories = w.categories.map((c) => `category.${c}`)
  return [...own, ...unbuilt, ...categories, ...(w === generic ? ['badge', 'explain'] : ['tagline'])].map((k) => `ws.${w.id}.${k}`)
}

describe('the workspace registry', () => {
  test('gives every module an id and categories of its own', () => {
    const ids = workspaces.map((w) => w.id)
    expect(new Set(ids).size).toBe(ids.length)
    expect(ids).not.toContain(generic.id)
    const categories = workspaces.flatMap((w) => w.categories)
    expect(new Set(categories).size).toBe(categories.length)
  })

  test('has every word of every module in both languages', () => {
    for (const w of [...workspaces, generic]) {
      for (const key of wordsOf(w)) {
        expect(lookup(key, 'zh-CN'), key).toBeTypeOf('string')
        expect(lookup(key, 'en'), key).toBeTypeOf('string')
      }
    }
  })

  test('groups the categories of one module into one line, tailored lines first', () => {
    const [first, second] = workspaces[1]!.categories
    const lines = resolveLines([info('unheard_of'), info(second!), info(first!), info(workspaces[0]!.categories[0]!)])
    expect(lines.map((l) => l.id)).toEqual([workspaces[0]!.id, workspaces[1]!.id, 'unheard_of'])
    expect(lines[1]!.categories).toEqual([first, second])
  })

  test('has no line for a tenant without products', () => {
    expect(resolveLines([])).toEqual([])
  })
})

describe('a category nobody registered', () => {
  const [line] = resolveLines([info('unheard_of', { capabilities: ['telemetry', 'ota'] })])
  const product: Pick<Product, 'thing_model' | 'presentation'> = {
    presentation: {},
    thing_model: {
      properties: [
        { id: 'level', name: 'Level', type: 'float', access: 'r', unit: 'm', min: 0, max: 5 },
        { id: 'pump', name: 'Pump', type: 'bool', access: 'rw' },
      ],
      events: [],
      services: [],
    },
  }

  test('gets the generic console under its own name, icon and colour', () => {
    expect(moduleFor('unheard_of')).toBe(generic)
    expect(line).toMatchObject({ id: 'unheard_of', generic: true, categoryName: 'Name of unheard_of', icon: 'bulb', tone: 'green' })
  })

  test('gets a complete console', () => {
    expect(menuFor(line!).map((e) => e.id)).toEqual(['dashboard', 'devices', 'alarms', 'screens', 'products', 'firmware'])
    expect(line!.module.dashboard).toBeTypeOf('function')
    expect(line!.module.header('unheard_of')).toBeTypeOf('function')
    const list = line!.module.list
    expect(list.cell).toBeDefined()
    const columns = list.columns({ line: line!, products: [product as Product], agents: [], groups: [], metrics: undefined, t: (k) => k } as ListContext)
    expect(columns.map((c) => c.id)).toEqual(['name', 'presence', 'p.level', 'p.pump', 'status', 'firmware'])
    expect(line!.module.headline({ values: { total: 3, online: 2 }, series: {}, breakdowns: {} })[0]).toMatchObject({ value: 2, of: 3 })
  })
})

describe('what follows from a thing model', () => {
  const product: Pick<Product, 'thing_model' | 'presentation'> = {
    thing_model: {
      properties: [
        { id: 'a', name: 'A', type: 'float', access: 'r', unit: 'W' },
        { id: 'b', name: 'B', type: 'float', access: 'r', unit: '℃', min: 0, max: 10 },
        { id: 'c', name: 'C', type: 'bool', access: 'rw' },
        { id: 'd', name: 'D', type: 'int', access: 'r' },
      ],
      events: [],
      services: [],
    },
    presentation: {},
  }

  test('without settings: the first values are key and listed, widgets follow the type', () => {
    expect(lineColumns([product]).map((p) => p.id)).toEqual(['a', 'b'])
    expect(dashboardFigures([product]).map((f) => [f.metric, f.property.widget])).toEqual([
      ['sum.a', 'number'],
      ['avg.b', 'gauge'],
      ['on.c', 'switch'],
    ])
  })

  test('settings decide what is listed, and a gauge without a range is a number', () => {
    const configured = { ...product, presentation: { d: { list: true, key: true, widget: 'gauge' as const } } }
    expect(lineColumns([configured]).map((p) => p.id)).toEqual(['d'])
    expect(dashboardFigures([configured])[0]!.property.widget).toBe('number')
  })
})

describe('adding hardware in the fake backend', () => {
  beforeEach(() => {
    requestContext.tenantId = 'ten-3'
    requestContext.locale = 'en'
    setScenario({ slow: false, fail: 'off', empty: false })
  })

  test('a new kind appears as a line, and editing the model changes its devices', async () => {
    const api = createFakeServices({ delay: 0 })
    expect(resolveLines((await api.tenants.context()).categories)).toEqual([])
    const product = await api.products.create({
      name: 'Tank sensor', category: 'tank', new_category: { name: 'Tanks', icon: 'gauge', tone: 'blue' }, protocol: 'mqtt-thing',
      capabilities: ['telemetry'], provisioning: 'pre_registered', presentation: {},
      thing_model: { properties: [{ id: 'level', name: 'Level', type: 'float', access: 'r' }], events: [], services: [] },
    })
    const lines = resolveLines((await api.tenants.context()).categories)
    expect(lines.map((l) => [l.id, l.generic])).toEqual([['tank', true]])

    const devices = (await api.devices.list({ categories: ['tank'], limit: 10 })).items
    expect(devices.length).toBeGreaterThan(0)
    const added = { id: 'salt', name: 'Salt', type: 'int' as const, access: 'r' as const }
    await api.products.updateThingModel(product.id, { ...product.thing_model, properties: [...product.thing_model.properties, added] })
    expect((await api.devices.properties(devices[0]!.id)).map((r) => r.property_id)).toEqual(['level', 'salt'])
    await api.products.updateThingModel(product.id, { ...product.thing_model, properties: [added] })
    expect((await api.devices.properties(devices[0]!.id)).map((r) => r.property_id)).toEqual(['salt'])
  })
})

// The same spirit as the import-direction test on the server: only a line's own
// module knows which kind of hardware it is for.
describe('category keys', () => {
  const root = join(import.meta.dirname, '../src')
  const keys = [...new Set([...workspaces.flatMap((w) => w.categories), ...seed().flatMap((t) => t.categories.map((c) => c.key))])]

  function sources(dir: string): string[] {
    return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
      const path = join(dir, entry.name)
      const at = relative(root, path)
      // The modules themselves and the fake data may name them.
      if (at === join('api', 'fake') || workspaces.some((w) => at === join('workspaces', w.id))) return []
      return entry.isDirectory() ? sources(path) : /\.(ts|vue)$/.test(entry.name) ? [path] : []
    })
  }

  test('appear only in the workspace modules and the fake seed', () => {
    expect(keys.length).toBeGreaterThanOrEqual(5)
    const pattern = new RegExp(`(?<![A-Za-z0-9_])(${keys.join('|')})(?![A-Za-z0-9_])`)
    const offenders = sources(root).flatMap((file) => {
      const found = readFileSync(file, 'utf8').match(pattern)
      return found ? [`${relative(root, file)}: ${found[1]}`] : []
    })
    expect(offenders).toEqual([])
  })
})
