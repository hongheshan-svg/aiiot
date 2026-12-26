import { beforeEach, describe, expect, test } from 'vitest'
import { requestContext } from '../src/api/context'
import { setScenario } from '../src/api/fake/scenario'
import { createFakeServices } from '../src/api/fake/services'

const create = () => createFakeServices({ delay: 0 })

beforeEach(() => {
  requestContext.tenantId = 'ten-1'
  requestContext.locale = 'en'
  setScenario({ slow: false, fail: 'off', empty: false })
})

describe('device list', () => {
  test('pages with cursors, without gaps or repeats', async () => {
    const api = create()
    const first = await api.devices.list({ limit: 100 })
    const second = await api.devices.list({ limit: 100, cursor: first.next_cursor })
    expect(first.items).toHaveLength(100)
    expect(first.total).toBeGreaterThan(2000)
    expect(new Set([...first.items, ...second.items].map((d) => d.id)).size).toBe(200)
    const last = await api.devices.list({ limit: 100, cursor: String(first.total! - 1) })
    expect(last.items).toHaveLength(1)
    expect(last.next_cursor).toBe('')
  })

  test('caps the page size at 100', async () => {
    expect((await create().devices.list({ limit: 5000 })).items).toHaveLength(100)
  })

  test('filters by product, state, presence and parent', async () => {
    const api = create()
    const offline = await api.devices.list({ product_id: 'gw', online: false, limit: 100 })
    expect(offline.items.map((d) => d.id).sort()).toEqual(['gw-2', 'gw-7'])
    const disabled = await api.devices.list({ status: 'disabled', limit: 100 })
    expect(disabled.items.map((d) => d.id)).toEqual(['toy-5'])
    const children = await api.devices.list({ parent_id: 'gw-1', limit: 100 })
    expect(children.items).toHaveLength(5)
  })

  test('a group includes its sub-groups, and sub-devices can be hidden', async () => {
    const api = create()
    const east = await api.devices.list({ group_id: 'grp-east', include_subgroups: true, limit: 100 })
    const building = await api.devices.list({ group_id: 'grp-b1', include_subgroups: true, limit: 100 })
    expect(east.total!).toBeGreaterThan(building.total!)
    const gatewaysOnly = await api.devices.list({ group_id: 'grp-east', include_subgroups: true, include_sub_devices: false, limit: 100 })
    expect(gatewaysOnly.items.every((d) => !d.parent_id)).toBe(true)
  })

  test('searches the name in the language shown', async () => {
    const found = await create().devices.list({ search: "duoduo's", limit: 20 })
    expect(found.items.map((d) => d.id)).toEqual(['toy-1'])
    expect(found.items[0]!.name).toBe("Duoduo's bear")
  })

  test('keeps tenants apart', async () => {
    const api = create()
    requestContext.tenantId = 'ten-3'
    expect((await api.devices.list({ limit: 20 })).total).toBe(0)
    await expect(api.devices.get('toy-1')).rejects.toMatchObject({ code: 'resource.not_found' })
  })
})

describe('commands and imports', () => {
  test('a command for an unreachable device is queued', async () => {
    const api = create()
    expect((await api.devices.setProperty('gw-2', 'report_interval', '20')).outcome).toBe('queued')
    expect((await api.devices.setProperty('gw-1', 'report_interval', '20')).outcome).toBe('applied')
    await expect(api.devices.setProperty('gw-1', 'report_interval', '5')).rejects.toMatchObject({ code: 'device.value_out_of_range' })
  })

  test('an import registers every row or none', async () => {
    const api = create()
    const product = (await api.products.list()).find((p) => p.provisioning === 'pre_registered')!
    const csv = 'device_key,name\nSN-0001,A\n,B\nSN-0001,C\n'
    const refused = await api.devices.import({ product_key: product.key, csv, dry_run: false }, 'attempt-1')
    expect(refused).toMatchObject({ total: 3, valid: 1, imported: 0 })
    expect(refused.errors.map((e) => [e.row, e.code])).toEqual([[2, 'required'], [3, 'device.already_exists']])
    const done = await api.devices.import({ product_key: product.key, csv: 'device_key\nSN-0001\n', dry_run: false }, 'attempt-2')
    expect(done).toMatchObject({ imported: 1, errors: [] })
  })

  test('the failing scenario fails once, then works', async () => {
    const api = create()
    setScenario({ fail: 'once' })
    await expect(api.products.list()).rejects.toMatchObject({ code: 'server.unavailable' })
    await expect(api.products.list()).resolves.toHaveLength(10)
  })
})
