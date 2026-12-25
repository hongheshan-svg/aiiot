import { beforeEach, describe, expect, test, vi } from 'vitest'
import { requestContext } from '../src/api/context'
import { createFakeScada } from '../src/api/fake/scada'
import { seed } from '../src/api/fake/seed'
import { nodeState, resolveRoles, STALE_AFTER_MS } from '../src/scada/model/binding'
import { advance, checkControl, type Command, type ControlRequest } from '../src/scada/model/command'
import { align, copy, createNode, emptyDocument, group, History, paste, publish, remove, restack, route, validate, withGroups } from '../src/scada/model/document'
import { applyRules } from '../src/scada/model/appearance'
import type { LiveFrame, RoleDef, Screen, ScreenDocument, Shape, Site } from '../src/scada/model/types'
import { probeScreen } from '../src/scada/model/probe'
import { symbolOf, symbols } from '../src/scada/symbols/library'
import { messages } from '../src/i18n'

function sample(): ScreenDocument {
  const doc = emptyDocument('mimic')
  doc.roles = [{ id: 'p', label: 'Pump', product: 'pump' }]
  const at = (id: string, x: number, y: number) => createNode(symbolOf('pump')!, { x, y }, 'main', { id })
  doc.nodes = [at('a', 0, 0), at('b', 100, 50), at('c', 300, 90)]
  doc.links = [{ id: 'l', kind: 'pipe', layer: 'main', from: { node: 'a', port: 'right' }, to: { node: 'b', port: 'left' }, vertices: [], flow: null }]
  return doc
}

describe('the screen document', () => {
  test('keeps groups together when copying, and gives the copy its own ids', () => {
    const doc = group(sample(), ['a', 'b'])
    expect(withGroups(doc, ['a']).sort()).toEqual(['a', 'b'])
    const clip = copy(doc, ['a'])
    expect([clip.nodes.length, clip.links.length]).toEqual([2, 1])
    const { document: next, ids } = paste(doc, clip, 20, 'main')
    expect(next.nodes).toHaveLength(5)
    expect(next.links).toHaveLength(2)
    expect(ids).not.toContain('a')
    expect(next.nodes.at(-1)!.group).not.toBe(doc.nodes[1]!.group)
    expect(next.links[1]!.from.node).toBe(ids[0])
    expect(validate(next, symbolOf)).toEqual([])
  })

  test('removes the lines of a removed node', () => {
    expect(remove(sample(), ['a']).links).toEqual([])
  })

  test('aligns, spreads and restacks without changing the original', () => {
    const doc = sample()
    expect(align(doc, ['a', 'b', 'c'], 'left').nodes.map((n) => n.x)).toEqual([0, 0, 0])
    expect(align(doc, ['a', 'b', 'c'], 'across').nodes.map((n) => n.x)).toEqual([0, 150, 300])
    expect(restack(doc, ['a'], 'front').nodes.map((n) => n.id)).toEqual(['b', 'c', 'a'])
    expect(restack(doc, ['c'], 'backward').nodes.map((n) => n.id)).toEqual(['a', 'c', 'b'])
    expect(doc.nodes.map((n) => n.x)).toEqual([0, 100, 300])
  })

  test('routes at right angles and honours hand-placed corners', () => {
    const from = { at: { x: 0, y: 0 }, out: { x: 1, y: 0 } }
    const to = { at: { x: 100, y: 60 }, out: { x: -1, y: 0 } }
    const points = route(from, to, [])
    expect(points[0]).toEqual(from.at)
    expect(points.at(-1)).toEqual(to.at)
    for (let i = 1; i < points.length; i++) expect(points[i]!.x === points[i - 1]!.x || points[i]!.y === points[i - 1]!.y).toBe(true)
    expect(route(from, to, [{ x: 5, y: 9 }])).toEqual([from.at, { x: 5, y: 9 }, to.at])
  })

  test('undoes and redoes', () => {
    const history = new History(sample())
    const first = history.present
    expect(history.commit(first)).toBe(false)
    history.commit(remove(first, ['c']))
    expect(history.undo().nodes).toHaveLength(3)
    expect(history.redo().nodes).toHaveLength(2)
  })

  test('freezes a published version, and editing the draft leaves it alone', () => {
    const screen: Screen = { id: 's', name: 'S', categories: [], draft: sample(), dirty: true, updatedAt: '', versions: [], assignments: {} }
    const out = publish(screen, '2026-01-01T00:00:00Z')
    expect(out.versions[0]!.number).toBe(1)
    expect(() => (out.versions[0]!.document.nodes[0]!.x = 9)).toThrow()
    out.draft.nodes[0]!.x = 9
    expect(out.versions[0]!.document.nodes[0]!.x).toBe(0)
    expect(publish(out, '2026-01-02T00:00:00Z').versions.map((v) => v.number)).toEqual([1, 2])
  })

  test('rejects bindings to unknown roles and lines to nowhere', () => {
    const doc = sample()
    doc.nodes[0]!.inputs.running = { role: 'nobody', property: 'running' }
    doc.links[0]!.to.port = 'middle'
    expect(validate(doc, symbolOf)).toEqual(['a: unknown role nobody', 'l: an end is not connected'])
  })

  test('builds the probe from real symbols', () => {
    const doc = probeScreen(200, 30, symbolOf)
    expect(doc.nodes).toHaveLength(200)
    expect(doc.nodes.filter((n) => n.symbol === 'pump')).toHaveLength(30)
  })
})

describe('symbols', () => {
  test('have words for themselves, their inputs, settings and actions in both languages', () => {
    for (const catalogue of [messages['zh-CN'], messages.en]) {
      const words = catalogue.scada
      for (const s of symbols) {
        expect(words.symbol, s.id).toHaveProperty(s.id)
        for (const i of s.inputs) expect(words.input, `${s.id}.${i.id}`).toHaveProperty(i.id)
        for (const p of s.props) expect(words.prop, `${s.id}.${p.id}`).toHaveProperty(p.id)
        for (const a of s.actions) expect(words.action).toHaveProperty(a.id)
      }
    }
    expect(symbols).toHaveLength(20)
  })

  test('change appearance by declared rules only', () => {
    const tank = symbolOf('tank')!
    const props = Object.fromEntries(tank.props.map((p) => [p.id, p.default]))
    const shapes = tank.draw(props, tank.width, tank.height)
    const state = { inputs: { level: { value: 2.5, quality: 'good' as const, time: 0 } }, quality: 'good' as const, offline: false, alarm: null }
    const after = applyRules(tank, shapes, props, state)
    const liquid = (list: Shape[]) => list.find((s) => s.part === 'liquid')!.attrs!
    expect(liquid(after).height).toBe(Number(liquid(shapes).height) / 2)
    expect(after.find((s) => s.part === 'value')!.textContent).toBe('2.5')
    expect(applyRules(tank, shapes, props, null)).toBe(shapes)
  })
})

const roles: RoleDef[] = [
  { id: 'first', label: '1', product: 'pump' },
  { id: 'second', label: '2', product: 'pump' },
  { id: 'level', label: 'L', product: 'level' },
]
const device = (id: string, product: string, address: string) => ({ id, product, address, name: id, online: true, encrypted: true })
const site: Site = { id: 's', name: 'S', devices: [device('b', 'pump', '10'), device('a', 'pump', '2'), device('t', 'level', '3')] }

describe('binding roles to a site', () => {
  test('fills roles by product in address order', () => {
    expect(resolveRoles(roles, site)).toEqual({ devices: { first: 'a', second: 'b', level: 't' }, missing: [] })
  })

  test('honours a choice made by hand and ignores one that no longer fits', () => {
    expect(resolveRoles(roles, site, { first: 'b' }).devices).toMatchObject({ first: 'b', second: 'a' })
    expect(resolveRoles(roles, site, { first: 't', level: 'gone' }).devices).toMatchObject({ first: 'a', level: 't' })
  })

  test('says which roles nothing can fill', () => {
    expect(resolveRoles(roles, { ...site, devices: [device('a', 'pump', '1')] }).missing).toEqual(['second', 'level'])
  })

  test('reports offline, stale, bad and unbound', () => {
    const node = createNode(symbolOf('meter')!, { x: 0, y: 0 }, 'main')
    node.inputs = { voltage: { role: 'm', property: 'v' }, current: { role: 'm', property: 'a' } }
    const now = 1_000_000
    const frame = (over: Partial<LiveFrame['devices'][string]['values']['v']> = {}, online = true): LiveFrame => ({
      time: now,
      alarms: [],
      history: {},
      devices: { d: { online, values: { v: { value: 1, quality: 'good', time: now, ...over }, a: { value: 2, quality: 'good', time: now } } } },
    })
    expect(nodeState(node, { m: 'd' }, frame()).quality).toBe('good')
    expect(nodeState(node, { m: 'd' }, frame({ time: now - STALE_AFTER_MS - 1 })).quality).toBe('stale')
    const bad = nodeState(node, { m: 'd' }, frame({ quality: 'bad' }))
    expect([bad.quality, bad.inputs.voltage!.value]).toEqual(['bad', null])
    expect(nodeState(node, { m: 'd' }, frame({}, false)).offline).toBe(true)
    expect(nodeState(node, {}, frame()).quality).toBe('unbound')
  })
})

describe('control', () => {
  const request: ControlRequest = {
    shared: false,
    permission: 'operate',
    property: { id: 'f', name: 'f', type: 'float', access: 'rw', min: 20, max: 50 },
    value: 30,
    online: true,
    offlinePolicy: 'refuse',
    encrypted: true,
    allowUnencrypted: false,
    currentQuality: 'good',
  }
  test.each([
    [{}, { ok: true, queue: false }],
    [{ shared: true }, { ok: false, reason: 'shared' }],
    [{ permission: 'edit' as const }, { ok: false, reason: 'permission' }],
    [{ permission: 'view' as const }, { ok: false, reason: 'permission' }],
    [{ value: 51 }, { ok: false, reason: 'range' }],
    [{ value: Number.NaN }, { ok: false, reason: 'range' }],
    [{ value: true }, { ok: false, reason: 'range' }],
    [{ encrypted: false }, { ok: false, reason: 'unencrypted' }],
    [{ encrypted: false, allowUnencrypted: true }, { ok: true, queue: false }],
    [{ online: false }, { ok: false, reason: 'offline' }],
    [{ online: false, offlinePolicy: 'queue' as const }, { ok: true, queue: true }],
    [{ currentQuality: 'stale' as const }, { ok: false, reason: 'stale_value' }],
  ])('checks %o', (change, verdict) => {
    expect(checkControl({ ...request, ...change })).toEqual(verdict)
  })

  const selected: Command = {
    id: 'c', deviceId: 'd', deviceName: 'd', siteName: 's', property: 'p', propertyName: 'p', unit: '', value: true, previous: false,
    readback: null, phase: 'selected', reason: null, actor: '', log: [{ phase: 'selected', at: 0 }],
  }
  const through = (...events: Parameters<typeof advance>[1][]) => events.reduce((c, e) => advance(c, e, 1), selected)

  test('goes from selection to a matching read-back', () => {
    const done = through({ type: 'confirm' }, { type: 'send' }, { type: 'ack' }, { type: 'readback', value: true })
    expect(done.log.map((l) => l.phase)).toEqual(['selected', 'confirmed', 'sent', 'acknowledged', 'succeeded'])
    expect(through({ type: 'confirm' }, { type: 'send' }, { type: 'ack' }, { type: 'readback', value: false }).phase).toBe('mismatch')
  })

  test('calls a timeout unknown and never sends again', () => {
    const unknown = through({ type: 'confirm' }, { type: 'send' }, { type: 'timeout' })
    expect(unknown.phase).toBe('unknown')
    for (const type of ['send', 'confirm', 'queue', 'ack'] as const) expect(advance(unknown, { type }, 2)).toBe(unknown)
  })

  test('cannot skip the confirmation, and a queued command can be cancelled', () => {
    expect(through({ type: 'send' }).phase).toBe('selected')
    expect(through({ type: 'confirm' }, { type: 'queue' }, { type: 'cancel' }).phase).toBe('cancelled')
  })
})

describe('the fake platform', () => {
  const memory = () => {
    const items = new Map<string, string>()
    return { getItem: (k: string) => items.get(k) ?? null, setItem: (k: string, v: string) => void items.set(k, v), removeItem: (k: string) => void items.delete(k) }
  }
  let api: ReturnType<typeof createFakeScada>
  const lines = ['industrial_gateway', 'field_meter']
  beforeEach(() => {
    requestContext.tenantId = 'ten-1'
    requestContext.locale = 'en'
    api = createFakeScada(seed(), { tick: 10, storage: memory() })
  })

  test('seeds valid screens whose roles identical sites fill without configuration', async () => {
    const { sites, products } = await api.context(lines)
    for (const [screen, prefix, count] of [['ten-1-room', 'room-', 3], ['ten-1-station', 'station-', 3]] as const) {
      const found = await api.get(screen)
      expect(validate(found.draft, symbolOf), screen).toEqual([])
      const own = sites.filter((s) => s.id.startsWith(prefix))
      expect(own).toHaveLength(count)
      for (const s of own) expect(resolveRoles(found.draft.roles, s).missing).toEqual([])
      // Every binding names a property its product really has.
      for (const n of found.draft.nodes) {
        for (const b of [...Object.values(n.inputs), ...Object.values(n.actions)]) {
          const role = found.draft.roles.find((r) => r.id === b.role)!
          expect(products.find((p) => p.key === role.product)!.properties.map((p) => p.id), `${screen} ${n.id}`).toContain(b.property)
        }
      }
    }
    for (const s of await api.list(['smart_plug'])) expect(validate(s.draft, symbolOf)).toEqual([])
    for (const s of await api.list(lines)) expect(validate(s.draft, symbolOf)).toEqual([])
  })

  test('publishes a new version and leaves the old one as it was', async () => {
    const screen = await api.get('ten-1-station')
    const draft = JSON.parse(JSON.stringify(screen.draft)) as ScreenDocument
    draft.nodes[0]!.x += 100
    await api.saveDraft(screen.id, screen.name, draft)
    const next = await api.publish(screen.id)
    expect(next.versions.map((v) => v.document.nodes[0]!.x)).toEqual([screen.draft.nodes[0]!.x, screen.draft.nodes[0]!.x + 100])
  })

  test('refuses editing and control without the permission', async () => {
    await api.setConditions({ permission: 'view' })
    await expect(api.publish('ten-1-station')).rejects.toMatchObject({ status: 403 })
    const command = await api.control({ siteId: 'station-1', deviceId: 'station-1-1', property: 'running', value: false, offline: 'refuse', queueMinutes: 1 })
    expect([command.phase, command.reason]).toEqual(['refused', 'permission'])
  })

  test('reads back a change, and reports a timeout as unknown', async () => {
    vi.useFakeTimers()
    const seen: Command[][] = []
    const subscription = await api.subscribe('station-1', () => {}, (c) => seen.push(c))
    const input = { siteId: 'station-1', deviceId: 'station-1-1', property: 'running', value: false, offline: 'refuse' as const, queueMinutes: 1 }
    await api.control(input)
    await vi.advanceTimersByTimeAsync(200)
    expect(seen.at(-1)![0]!.phase).toBe('succeeded')
    await api.setConditions({ nextResult: 'timeout' })
    await api.control({ ...input, value: true })
    await vi.advanceTimersByTimeAsync(500)
    expect(seen.at(-1)![0]!.phase).toBe('unknown')
    subscription.stop()
    vi.useRealTimers()
  })

  test('limits a share link to its version, site and devices', async () => {
    const share = await api.createShare({ screenId: 'ten-1-room', version: 1, siteId: 'room-1', hours: 1, embedOrigins: [] })
    requestContext.tenantId = ''
    const opened = await api.openShare(share.token)
    expect(opened.site.devices.map((d) => d.id).sort()).toEqual(Object.values(share.assignments).sort())
    const frames: LiveFrame[] = []
    const subscription = await api.subscribe('room-2', (f) => frames.push(f), () => expect.unreachable('a share gets no commands'), share.token)
    expect(Object.keys(frames[0]!.devices).every((id) => id.startsWith('room-1-'))).toBe(true)
    subscription.stop()
    requestContext.tenantId = 'ten-1'
    await api.revokeShare(share.token)
    await expect(api.openShare(share.token)).rejects.toMatchObject({ code: 'scada.share_not_found' })
    await expect(api.createShare({ screenId: 'ten-1-room', version: 7, siteId: 'room-1', hours: 1, embedOrigins: [] })).rejects.toMatchObject({ code: 'scada.share_needs_version' })
  })
})
