import { beforeEach, describe, expect, test } from 'vitest'
import { requestContext } from '@/api/context'
import { createFakeServices } from '@/api/fake/services'
import { permissionsOf } from '@/api/fake/access'
import { createHttpServices } from '@/api/http'
import { ApiError } from '@/api/services'
import type { Display, ImportReport, ThingModel } from '@/api/types'
import { cardIds, cleanDisplay, lookOf, type FallbackWords } from '@/derive/appDisplay'
import { claimErrors, claimRows } from '@/lib/claim'
import { parseCsv, toCsv, unguard, writeCsv } from '@/lib/csv'
import { guarded } from '@/lib/guarded'
import { importProblem, importResultTable, importRows, readBack } from '@/lib/importReport'
import { pickText, withText } from '@/lib/localized'
import { visibleNavigation } from '@/lib/nav'
import { i18n } from '@/i18n'
import '@/i18n/admin'
import { buildSites } from '@/derive/sites'
import type { Device } from '@/api/types'

beforeEach(() => {
  requestContext.tenantId = 'ten-1'
  requestContext.locale = 'en'
  i18n.global.locale.value = 'en'
})

describe('confirming what takes a device from its holder', () => {
  const bound = new ApiError(409, 'device.bound')

  test('asks for the key only when the server says somebody holds it', async () => {
    const sent: (string | undefined)[] = []
    const action = guarded('KEY-1', false, async (confirm) => {
      sent.push(confirm)
      if (!confirm) throw bound
      return 'done'
    })
    expect(action.ready('')).toBe(true)
    expect(await action.submit('')).toEqual({ held: true })
    expect(action.needsKey()).toBe(true)
    expect(action.ready('key-1')).toBe(false)
    expect(action.ready('KEY-1')).toBe(true)
    expect(await action.submit('KEY-1')).toEqual({ held: false, result: 'done' })
    expect(sent).toEqual([undefined, 'KEY-1'])
  })

  test('sends nothing for a holder until the key is typed exactly', async () => {
    let calls = 0
    const action = guarded('KEY-1', true, async () => ++calls)
    expect(await action.submit('KEY-')).toEqual({ held: true })
    expect(calls).toBe(0)
  })

  test('keeps the attempt for a repeat of the same request only', async () => {
    const attempts: string[] = []
    let fail = true
    const action = guarded('k', false, async (confirm, attempt) => {
      attempts.push(attempt)
      if (fail) throw new ApiError(0, 'console.network')
      if (!confirm) throw bound
    })
    await expect(action.submit('')).rejects.toMatchObject({ code: 'console.network' })
    fail = false
    await action.submit('')
    await action.submit('k')
    expect(attempts[1]).toBe(attempts[0])
    expect(attempts[2]).not.toBe(attempts[0])
  })
})

describe('the demo of device operations', () => {
  async function signedIn(username: string) {
    const api = createFakeServices({ delay: 0 })
    await api.auth.login(username, 'x')
    return api
  }

  test('a held device is reset only with its key', async () => {
    const api = await signedIn('admin')
    const toy = (await api.devices.list({ limit: 100, bound: true })).items[0]!
    await expect(api.devices.reset(toy.id, undefined, 'a1')).rejects.toMatchObject({ code: 'device.bound' })
    await expect(api.devices.reset(toy.id, 'wrong', 'a2')).rejects.toMatchObject({ code: 'device.bound' })
    expect((await api.devices.reset(toy.id, toy.device_key, 'a3')).bindings).toBe(1)
    expect((await api.devices.get(toy.id)).status).toBe('inactive')
  })

  test('claim codes go to registered devices nobody holds, all or none', async () => {
    const api = await signedIn('admin')
    const all = (await api.devices.list({ limit: 100, behind_gateway: false })).items
    const products = await api.products.list()
    const free = all.filter((d) => !d.owner_label && products.find((p) => p.id === d.product_id)!.provisioning === 'pre_registered')[0]!
    const held = all.find((d) => d.owner_label)!
    const made = await api.devices.createClaimCode(free.id, 3600)
    expect(made.code).toMatch(/^[0-9A-Z]{5}(-[0-9A-Z]{5}){3}$/)
    expect(made.expires_at).not.toBeNull()
    await expect(api.devices.createClaimCodes([free.id, held.id])).rejects.toMatchObject({ fields: [{ field: 'device_ids.1' }] })
  })
})

describe('permission gating', () => {
  const offered = (permissions: string[]) => visibleNavigation((p) => permissions.includes(p)).flatMap((g) => g.items.map((i) => i.id))

  test('keeps reset and delete from those who only run devices', () => {
    for (const role of ['viewer', 'operator'] as const) {
      expect(permissionsOf(role, [])).not.toContain('device.reset')
      expect(permissionsOf(role, [])).not.toContain('device.delete')
    }
    expect(permissionsOf('tenant_admin', [])).toEqual(expect.arrayContaining(['device.reset', 'device.delete']))
  })

  test('offers categories only to who may read products', () => {
    expect(offered(['product.read'])).toContain('categories')
    expect(offered(['device.read'])).not.toContain('categories')
  })
})

/** The API behind the HTTP backend, recording what it is asked. */
function server(answer: (url: string, body: unknown) => unknown) {
  const calls: { method: string; url: string; body: unknown; headers: Record<string, string> }[] = []
  const fetch = (async (url: unknown, init?: RequestInit) => {
    const path = String(url).replace('/api/admin/v1', '')
    const body = init?.body ? JSON.parse(String(init.body)) : undefined
    calls.push({ method: init?.method ?? 'GET', url: path, body, headers: (init?.headers ?? {}) as Record<string, string> })
    const out = path === '/auth/login'
      ? { access_token: 'a', refresh_token: 'r', expires_in: 900, account: { id: 'u', username: 'u', role: 'tenant_admin' } }
      : answer(path, body)
    return new Response(JSON.stringify(out), { status: 200 })
  }) as typeof globalThis.fetch
  const items = new Map<string, string>()
  const storage = { getItem: (k: string) => items.get(k) ?? null, setItem: (k: string, v: string) => void items.set(k, v), removeItem: (k: string) => void items.delete(k) }
  const api = createHttpServices({ fetch, storage })
  return { api, calls, login: () => api.auth.login('u', 'placeholder') }
}

describe('the HTTP backend', () => {
  test('sends the confirmation and the attempt of a reset', async () => {
    const s = server(() => ({ bindings: 1, conversations: 0, messages: 0, recordings: 0, commands: 0 }))
    await s.login()
    await s.api.devices.reset('d1', 'KEY-1', 'attempt-0001')
    expect(s.calls.at(-1)).toMatchObject({ method: 'POST', url: '/devices/d1/reset', body: { confirm: 'KEY-1' }, headers: { 'Idempotency-Key': 'attempt-0001' } })
  })

  test('asks the list for the new filters', async () => {
    const s = server(() => ({ items: [], next_cursor: '', total: 0 }))
    await s.login()
    await s.api.devices.list({ limit: 20, alarm: 'unacknowledged', answering: false, group_id: 'g1', include_subgroups: true })
    expect(s.calls.at(-1)!.url).toBe('/devices?group_id=g1&include_subgroups=true&alarm=unacknowledged&answering=false&limit=20')
  })

  test('takes the group tree from its own operation', async () => {
    const node = { id: 'g1', parent_id: null, name: 'Site', kind: '', device_count: 1, subtree_device_count: 3, subtree_online_count: 0, subtree_alarmed_count: 0 }
    const s = server(() => ({ items: [node], next_cursor: '', total: 1, ungrouped_device_count: 0 }))
    await s.login()
    expect(await s.api.devices.groups()).toMatchObject([{ id: 'g1', subtree_device_count: 3 }])
    expect(s.calls.at(-1)!.url).toBe('/group-tree?limit=100')
  })
})

describe('import', () => {
  const table = parseCsv('\uFEFFdevice_key,name\r\nA-1,"Pump, north"\r\n\r\n=1+1,"say ""hi"""\n')
  const report: ImportReport = { dry_run: true, total: 2, valid: 1, imported: 0, errors: [{ row: 2, field: 'device_key', code: 'device.already_exists' }] }

  test('reads quoted cells and skips blank lines, as the server counts rows', () => {
    expect(table).toEqual([['device_key', 'name'], ['A-1', 'Pump, north'], ['=1+1', 'say "hi"']])
  })

  test('puts each error on its row, in the console’s words', () => {
    expect(importRows(report, table).map((r) => r.problems)).toEqual(['', 'device_key: This device is already registered'])
    expect(importProblem({ row: 1, code: 'required' })).toBe('Required')
    expect(importProblem({ row: 1, code: 'something.new' })).toBe(i18n.global.t('errors.unknown'))
  })

  test('every leading character a spreadsheet would run is defused and read back', () => {
    for (const value of ['=1+1', '+1', '-1', '@a', '\tx', '\rx']) {
      const cell = parseCsv(toCsv([[value]]))[0]![0]
      expect(cell).toBe(`'${value}`)
      expect(unguard(cell!)).toBe(value)
    }
    expect(unguard("'quoted'")).toBe("'quoted'")
  })

  test('a downloaded result can be imported again', () => {
    const words = { row: 'Line', result: 'Result', ok: 'ok', held: 'held', done: 'done' }
    const again = readBack(parseCsv(toCsv(importResultTable(report, table, words))))
    expect(again).toEqual(table)
    expect(parseCsv(writeCsv(again))).toEqual(table)
  })

  test('the downloaded result keeps every row and defuses formulas', () => {
    const words = { row: 'Line', result: 'Result', ok: 'ok', held: 'held', done: 'done' }
    const out = importResultTable(report, table, words)
    expect(out.map((r) => r.at(-1))).toEqual(['Result', 'held', 'device_key: This device is already registered'])
    expect(toCsv(out)).toContain("'=1+1,\"say \"\"hi\"\"\"")
    expect(importResultTable({ ...report, dry_run: false, imported: 2, errors: [] }, table, words)[1]!.at(-1)).toBe('done')
  })
})

describe('claim code documents', () => {
  test('name refused devices and list what was made', () => {
    expect(claimErrors([{ field: 'device_ids.1', code: 'not_allowed' }], [{ name: 'a' }, { name: 'b' }])).toEqual(['b'])
    const rows = claimRows([{ device_id: 'd', device_key: 'k', code: 'C', expires_at: null }], ['n', 'k', 'c', 'e'], () => 'Name', () => 'never')
    expect(rows).toEqual([['n', 'k', 'c', 'e'], ['Name', 'k', 'C', 'never']])
  })
})

describe('app display', () => {
  const model: ThingModel = {
    properties: [
      { id: 'temp', name: 'temp', type: 'float', access: 'r' },
      { id: 'relay', name: 'Relay', type: 'bool', access: 'rw' },
      { id: 'raw', name: 'raw', type: 'json', access: 'r' },
      { id: 'mode', name: 'Mode', type: 'enum', access: 'rw', options: [{ value: 'a' }] },
    ],
    events: [],
    services: [{ id: 'reboot', name: 'Restart' }, { id: 'x', name: 'x' }, { id: 'secret', name: 'Secret', hidden: true }],
  }
  const words: FallbackWords = {
    thing: 'Device', bind: 'Add a device', unbind: 'Remove the device', named: (kind, thing) => `${kind} ${thing}`,
    status: 'Status', controls: 'Controls', actions: 'Actions',
  }

  test('follows the thing model where nothing is set', () => {
    const look = lookOf({}, model, {}, words, 'en')
    expect(look.card.map((p) => p.id)).toEqual(['temp', 'relay', 'mode'])
    expect(look.sections.map((s) => [s.title, s.properties.length, s.services.length, s.trend])).toEqual([['Status', 2, 0, true], ['Controls', 2, 0, false], ['Actions', 0, 1, false]])
    expect(cardIds({}, model, { mode: { list: true }, temp: { key: true } })).toEqual(['mode', 'temp'])
    expect(cardIds({ card: [] }, model, {})).toEqual([])
  })

  test('takes the words and order that are set, in the reader’s language', () => {
    const display: Display = {
      words: { thing: { 'zh-CN': '水泵', en: 'Pump' } },
      sections: [{ title: { en: 'Run' }, properties: ['mode', 'relay', 'gone'] }],
    }
    const look = lookOf(display, model, {}, words, 'zh-Hans')
    expect(look.thing).toBe('水泵')
    expect(look.sections[0]!.properties.map((p) => p.id)).toEqual(['mode', 'relay'])
    expect(lookOf({}, model, {}, { ...words, category: 'Pump' }, 'en').bind).toBe('bind Pump')
  })

  test('stores only what the thing model still has and what says something', () => {
    const display: Display = {
      module: ' ',
      card: ['gone', 'raw', 'temp'],
      sections: [{ title: { en: 'Old' }, properties: ['gone'] }, { title: { en: 'Kept' }, properties: ['temp'], services: ['secret', 'tool'] }],
      properties: { gone: { confirm: true }, temp: { confirm: true }, relay: { confirm: false }, mode: { options: { b: { en: 'B' } } } },
      services: { tool: { name: { en: 'Tool' } }, secret: { confirm: true } },
    }
    expect(cleanDisplay(display, model, false)).toEqual({ card: ['temp'], sections: [{ title: { en: 'Kept' }, properties: ['temp'], services: [] }], properties: { relay: { confirm: false } } })
    expect(cleanDisplay(display, model, true).services).toEqual({ tool: { name: { en: 'Tool' } } })
  })

  test('keeps the other languages of a text', () => {
    expect(withText({ 'en-US': 'a', ja: 'j' }, 'en', 'b')).toEqual({ 'en-US': 'b', ja: 'j' })
    expect(withText({ en: 'a' }, 'en', '')).toBeUndefined()
    expect(pickText({ ja: 'j' }, 'zh-CN')).toBe('j')
  })
})

describe('the state of a site', () => {
  const gateway = (online: boolean, seen: boolean) =>
    ({ id: `g${online}${seen}${Math.random()}`, name: 'g', parent_id: null, group_id: null, status: seen ? 'active' : 'inactive', online, last_seen_at: seen ? '2026-01-01T00:00:00Z' : null, answering: null }) as Device
  const stateOf = (...devices: Device[]) => buildSites({ devices, groups: [], alarms: [], text: (s) => s, noSite: '-' }, { categories: [] })[0]!

  test('is normal only with every gateway online and nothing wrong', () => {
    expect(stateOf(gateway(true, true)).state).toBe('ok')
    expect(stateOf(gateway(false, false), gateway(false, false)).state).toBe('never')
    expect(stateOf(gateway(true, true), gateway(false, false))).toMatchObject({ state: 'offline', offline: 1, total: 2 })
    expect(stateOf(gateway(false, true)).state).toBe('offline')
  })
})
