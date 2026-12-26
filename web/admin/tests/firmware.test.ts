import { describe, expect, test } from 'vitest'
import { requestContext } from '@/api/context'
import { createFakeServices } from '@/api/fake/services'
import type { Firmware, Upgrade } from '@/api/firmware'
import { createHttpServices } from '@/api/http'
import { capabilitiesOf } from '@/api/http/map'
import type { Posted } from '@/api/http/client'
import type { Device, Product } from '@/api/types'
import { blockedBy, compareVersions, devicesRunning, newerReleases } from '@/derive/firmware'

const image = (version: string, spec: Partial<Firmware> = {}) =>
  ({ id: version, product_id: 'p', version, component: '', board_type: '', min_version: '', status: 'released', ...spec }) as Firmware

describe('what a device could run', () => {
  test('versions are dotted integers, anything else is not comparable', () => {
    expect(compareVersions('2.10.0', '2.9.1')).toBe(1)
    expect(compareVersions('2.6', '2.6.0')).toBe(0)
    expect(compareVersions('', '1.0')).toBeNull()
    expect(compareVersions('1.0-rc1', '1.0')).toBeNull()
  })
  test('only released, newer images of this board that accept this version', () => {
    const library = [
      image('2.7.0'), image('2.9.0', { status: 'draft' }), image('2.8.0', { board_type: 'other' }),
      image('3.0.0', { min_version: '2.7.0' }), image('2.5.0'), image('2.7.1', { component: 'dsp' }),
    ]
    expect(newerReleases(library, 'p', '', 'board', '2.6.1').map((f) => f.version)).toEqual(['2.7.0'])
    expect(newerReleases(library, 'p', '', 'board', '')).toEqual([])
  })
  test('says why nothing reaches a device, the most basic reason first', () => {
    const device = { status: 'active', parent_id: null, link_encrypted: true, firmware_version: '1.0.0' } as Device
    const product = { allow_plaintext_control: false } as Product
    const upgrade = (spec: Partial<Upgrade>) => ({ status: 'pending', error: '', attempts: 0, ...spec }) as Upgrade
    expect(blockedBy(device, product, [])).toBeNull()
    expect(blockedBy({ ...device, parent_id: 'g' }, product, [])).toBe('behind_gateway')
    expect(blockedBy({ ...device, link_encrypted: false }, product, [])).toBe('insecure_link')
    expect(blockedBy({ ...device, link_encrypted: false }, { ...product, allow_plaintext_control: true }, [])).toBeNull()
    expect(blockedBy(device, product, [upgrade({ error: 'unusable_address' })])).toBe('unusable_address')
    expect(blockedBy(device, product, [upgrade({ status: 'failed', attempts: 3 })])).toBe('given_up')
    expect(blockedBy({ ...device, firmware_version: '' }, product, [])).toBe('no_version')
  })
})

test('the server says which products take firmware', () => {
  expect(capabilitiesOf({ protocol: 'anything', capabilities: ['voice'], takes_firmware: true })).toEqual(['voice', 'ota'])
  expect(capabilitiesOf({ protocol: 'xiaozhi', capabilities: [], takes_firmware: false })).toEqual([])
})

test('devices that run an image: its component, its board or any, the same version', () => {
  const row = (spec: object) => ({ product_id: 'p', component: '', board_type: 'b', version: '1.0', devices: 1, ...spec })
  const rows = [row({}), row({ board_type: 'c', devices: 2, version: '1.0.0' }), row({ component: 'dsp' }), row({ product_id: 'q' })]
  expect(devicesRunning(rows, image('1.0.0'))).toBe(3)
  expect(devicesRunning(rows, image('1.0.0', { board_type: 'c' }))).toBe(2)
})

async function demo(username: string) {
  const api = createFakeServices({ delay: 0 })
  await api.auth.login(username, 'x')
  requestContext.tenantId = 'ten-1'
  return api
}
const file = (name: string) => new File(['image'], name)

describe('the demo firmware', () => {
  test('upload, release, a campaign that moves on, then withdrawal', async () => {
    const api = await demo('admin')
    const input = { product_id: 'toy', version: '3.0.0', file: file('app-3.0.1.bin') }
    await expect(api.firmware.upload(input)).rejects.toMatchObject({ code: 'request.validation_failed', fields: [{ field: 'version' }] })
    const made = await api.firmware.upload({ ...input, file: file('app.bin') })
    expect(made.status).toBe('draft')
    await expect(api.firmware.upload({ ...input, file: file('app.bin') })).rejects.toMatchObject({ code: 'firmware.already_exists' })
    await api.firmware.release(made.id)
    const draft = await api.firmware.createCampaign({ firmware_id: made.id, target: 'all', failure_percent: 100 }, 'a')
    await api.firmware.act(draft.id, 'start')
    let campaign = draft
    for (let i = 0; i < 6; i++) campaign = await api.firmware.campaign(draft.id)
    expect(campaign.progress!.succeeded).toBeGreaterThan(0)
    await api.firmware.withdraw(made.id)
    expect(await api.firmware.campaign(draft.id)).toMatchObject({ status: 'done', pause_reason: 'withdrawn' })
  })
  test('answers what the server answers about versions, limits and one device', async () => {
    const api = await demo('admin')
    expect((await api.firmware.limits()).max_size).toBeGreaterThan(0)
    const rows = await api.firmware.versions()
    expect(rows.reduce((n, r) => n + r.devices, 0)).toBeGreaterThan(0)
    const state = await api.firmware.deviceState('toy-1')
    expect(state.available.map((f) => f.status)).toEqual(state.available.map(() => 'released'))
    expect(typeof state.blocked).toBe('string')
    const made = await api.firmware.createCampaign({ firmware_id: 'fw-toy', target: 'all' }, 'b')
    expect(made.name).toBe('')
  })
  test('pauses by itself when too many fail', async () => {
    const api = await demo('admin')
    const made = await api.firmware.createCampaign({ firmware_id: 'fw-toy', target: 'all', failure_percent: 0, failure_minimum: 1 }, 'a')
    await api.firmware.act(made.id, 'start')
    let campaign = made
    for (let i = 0; i < 8 && campaign.status !== 'paused'; i++) campaign = await api.firmware.campaign(made.id)
    expect(campaign).toMatchObject({ status: 'paused', pause_reason: 'failure_rate' })
  })
})

test('an upload goes as a form with the file last, progress told, and a new token after a 401', async () => {
  const posted: Posted[] = []
  let issued = 0
  const api = createHttpServices({
    storage: (() => {
      const items = new Map<string, string>()
      return { getItem: (k: string) => items.get(k) ?? null, setItem: (k: string, v: string) => void items.set(k, v), removeItem: (k: string) => void items.delete(k) }
    })(),
    fetch: (async () =>
      new Response(JSON.stringify({
        access_token: `access-${++issued}`, refresh_token: 'r', expires_in: 900,
        account: { id: 'a', username: 'u', role: 'tenant_admin', status: 'active', created_at: '2027-01-01T00:00:00Z' },
      }))) as typeof fetch,
    postForm: async (request) => {
      posted.push(request)
      request.onProgress?.(1)
      return posted.length === 1
        ? { status: 401, text: JSON.stringify({ code: 'auth.token_expired' }) }
        : { status: 201, text: JSON.stringify({ id: 'f1' }) }
    },
  })
  await api.auth.login('u', 'placeholder').catch(() => {})
  const shares: number[] = []
  const made = await api.firmware.upload(
    { product_id: 'p', version: '1.0.1', component: '', file: file('a.bin'), release_notes: { en: 'x' } },
    { onProgress: (s) => shares.push(s) },
  )
  expect(made.id).toBe('f1')
  expect([...posted[0]!.form.keys()]).toEqual(['product_id', 'version', 'release_notes', 'file'])
  expect(posted.map((p) => p.headers.Authorization)).toEqual(['Bearer access-1', 'Bearer access-2'])
  expect(posted[0]!.headers['Content-Type']).toBeUndefined()
  expect(shares).toEqual([1, 1])
})
