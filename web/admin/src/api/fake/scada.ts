// The server's half of the screens, faked: storage, immutable versions, sites,
// share links, live values and the control pipeline with its checks.
import { resolveRoles } from '@/scada/model/binding'
import { advance, checkControl, isFinal, type Command, type CommandEvent } from '@/scada/model/command'
import { clone, emptyDocument, freeze, publish, validate } from '@/scada/model/document'
import type { DemoConditions, ScadaService, ShareLink, SharedScreen } from '@/scada/model/service'
import type { LiveAlarm, LiveDevice, LiveFrame, ScadaProduct, Screen, Site } from '@/scada/model/types'
import { symbolOf } from '@/scada/symbols/library'
import { requestContext } from '../context'
import { ApiError } from '../services'
import { demoScreens } from './scadaSeed'
import { ago, random, type TenantData } from './seed'
import { localize, tx } from './text'

const STORAGE_KEY = 'aiiot.admin.scada.v1'
const HISTORY = 60

interface Stored {
  /** Screens the reviewer made or changed; the others come from the seed. */
  screens: Screen[]
  removed: string[]
  shares: ShareLink[]
}

export interface FakeScadaOptions {
  /** Which seeded tenant to show, when the signed-in one is not a seeded one. */
  tenant?: () => string
  tick?: number
  storage?: Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>
}

export function createFakeScada(tenants: TenantData[], options: FakeScadaOptions = {}): ScadaService {
  const tenantId = options.tenant ?? (() => requestContext.tenantId)
  const storage = options.storage ?? (typeof localStorage === 'undefined' ? undefined : localStorage)
  const tick = options.tick ?? 1000
  const conditions: DemoConditions = { permission: 'operate', nextResult: 'ok', encrypted: true, optIn: false, offline: false, stalled: false }
  let serial = Date.now() % 100_000

  const all = (): Record<string, Stored> => {
    try {
      return JSON.parse(storage?.getItem(STORAGE_KEY) ?? '{}') as Record<string, Stored>
    } catch {
      return {}
    }
  }
  const stored = (tenant: string): Stored => all()[tenant] ?? { screens: [], removed: [], shares: [] }
  const keep = (tenant: string, value: Stored) => storage?.setItem(STORAGE_KEY, JSON.stringify({ ...all(), [tenant]: value }))

  function data(id = tenantId()): TenantData {
    const found = tenants.find((t) => t.tenant.id === id)
    if (!found) throw new ApiError(401, 'auth.unauthorized')
    return found
  }
  const speak = <T>(value: T): T => localize(value, requestContext.locale)

  function screens(): Screen[] {
    const t = data()
    const own = stored(t.tenant.id)
    const changed = new Map(own.screens.map((s) => [s.id, s]))
    const seeded = demoScreens(t).map((s) => changed.get(s.id) ?? s)
    const made = own.screens.filter((s) => !seeded.some((x) => x.id === s.id))
    return [...seeded, ...made].filter((s) => !own.removed.includes(s.id))
  }
  function find(id: string): Screen {
    const found = screens().find((s) => s.id === id)
    if (!found) throw new ApiError(404, 'resource.not_found')
    const copy = clone(speak(found))
    copy.versions.forEach(freeze)
    return copy
  }
  function put(screen: Screen): Screen {
    const tenant = data().tenant.id
    const own = stored(tenant)
    keep(tenant, { ...own, screens: [...own.screens.filter((s) => s.id !== screen.id), screen] })
    return find(screen.id)
  }
  const mayEdit = () => {
    if (conditions.permission === 'view') throw new ApiError(403, 'scada.permission_denied')
  }

  function products(t: TenantData, categories?: string[]): ScadaProduct[] {
    return t.products
      .filter((p) => !categories || categories.includes(p.category))
      .map((p) => ({ key: p.key, name: p.name, properties: p.thing_model.properties, allowUnencryptedControl: conditions.optIn }))
  }

  /** A gateway with its instruments is a site; devices without one are grouped by floor. */
  function sites(t: TenantData, categories: string[]): Site[] {
    const keyOf = new Map(t.products.map((p) => [p.id, p]))
    const mine = t.devices.filter((d) => categories.includes(keyOf.get(d.product_id)!.category))
    const toSite = (d: (typeof mine)[number]) => ({
      id: d.id,
      name: d.name,
      product: keyOf.get(d.product_id)!.key,
      address: d.address || d.serial_number,
      online: d.status === 'active' && d.online,
      encrypted: conditions.encrypted,
    })
    const gateways = mine.filter((d) => mine.some((c) => c.parent_id === d.id))
    if (gateways.length) {
      // The identical demo sites lead, so that a screen opens on one of them.
      const demo = (id: string) => Number(/(room|station)-\d$/.test(id))
      return gateways.sort((a, b) => demo(b.id) - demo(a.id)).map((g) => ({
        id: g.id,
        name: g.name,
        devices: [g, ...mine.filter((d) => d.parent_id === g.id)].map(toSite),
      }))
    }
    return Array.from({ length: Math.ceil(mine.length / 6) }, (_, i) => ({
      id: `${t.tenant.id}-${categories.join('-')}-floor-${i + 1}`,
      name: tx(`${i + 1} 层办公区`, `Floor ${i + 1} offices`),
      devices: mine.slice(i * 6, i * 6 + 6).map(toSite),
    }))
  }
  function siteOf(t: TenantData, id: string): Site {
    const found = sites(t, t.categories.map((c) => c.key)).find((s) => s.id === id) ??
      t.categories.flatMap((c) => sites(t, [c.key])).find((s) => s.id === id)
    if (!found) throw new ApiError(404, 'resource.not_found')
    return found
  }

  // ---- Live values ----

  const live = new Map<string, LiveDevice>()
  const history = new Map<string, (number | null)[]>()
  const rand = random(99)
  const commands: Command[] = []
  const listeners = new Set<{ tenant: string; siteId: string; only: Set<string> | null; frame: (f: LiveFrame) => void; commands: ((c: Command[]) => void) | null }>()
  let timer: ReturnType<typeof setInterval> | undefined

  /** Seeded faults, so that stale and bad values can be seen. */
  const frozen = (id: string) => /room-\d-3$/.test(id) || /station-1-6$/.test(id)
  const broken = (id: string, property: string) => /room-\d-2$/.test(id) && property === 'current_a'

  function device(t: TenantData, id: string): LiveDevice {
    const found = live.get(id)
    if (found) return found
    const d = t.devices.find((x) => x.id === id)!
    const online = d.status === 'active' && d.online
    const age = online ? (frozen(id) ? 90_000 : 0) : 47 * 60_000
    const values = Object.fromEntries(
      (t.reports.get(id) ?? []).map((r) => {
        let value = r.value
        if (/station-2-2$/.test(id) && r.property_id === 'fault') value = true
        if (/station-2-2$/.test(id) && r.property_id === 'running') value = false
        const bad = broken(id, r.property_id)
        return [r.property_id, { value: bad ? null : value, quality: bad ? ('bad' as const) : ('good' as const), time: Date.now() - age }]
      }),
    )
    const state: LiveDevice = { online, values }
    live.set(id, state)
    return state
  }

  const num = (d: LiveDevice, key: string): number => Number(d.values[key]?.value ?? 0)
  function setValue(d: LiveDevice, key: string, value: number | boolean): void {
    const v = d.values[key]
    if (v && v.quality !== 'bad') {
      v.value = value
      v.time = Date.now()
    }
  }
  const jitter = (around: number, spread: number) => Math.round((around + (rand() - 0.5) * spread) * 100) / 100
  const drift = (value: number, low: number, high: number, step: number) => Math.round(Math.min(high, Math.max(low, value + (rand() - 0.5) * step)) * 100) / 100

  /** One second of a plausible plant: what is switched off draws nothing. */
  function step(t: TenantData, site: Site): void {
    const ids = site.devices.map((d) => d.id)
    const states = ids.map((id) => device(t, id))
    const pumping = states.filter((s) => s.values.running?.value === true).length
    const inflow = states.some((s) => s.values.opened?.value === true)
    ids.forEach((id, i) => {
      const s = states[i]!
      if (!s.online || frozen(id)) return
      const has = (key: string) => key in s.values
      for (const v of Object.values(s.values)) if (v.quality !== 'bad') v.time = Date.now()
      if (has('relay')) {
        const on = s.values.relay!.value === true
        const load = 8 + (i % 4) * 5
        setValue(s, 'voltage_a', jitter(229.5, 2.4))
        setValue(s, 'current_a', on ? jitter(load * 1.55, 2.2) : 0)
        setValue(s, 'active_power', on ? jitter(load, 1.4) : 0)
        setValue(s, 'energy_total', Math.round((num(s, 'energy_total') + (on ? load / 3600 : 0)) * 100) / 100)
      }
      if (has('running')) {
        const on = s.values.running!.value === true
        setValue(s, 'current_a', on ? jitter(num(s, 'frequency') * 0.46, 0.8) : 0)
        setValue(s, 'pressure', on ? jitter(num(s, 'frequency') * 0.011, 0.02) : jitter(0.06, 0.01))
      }
      if (has('level')) setValue(s, 'level', drift(num(s, 'level') + (inflow ? 0.028 : 0) - 0.013 * pumping, 0.3, 4.8, 0.02))
      if (has('temperature')) setValue(s, 'temperature', drift(num(s, 'temperature'), 21, 31, 0.3))
      if (has('humidity')) setValue(s, 'humidity', drift(num(s, 'humidity'), 40, 70, 1))
      if (has('power_on')) {
        const on = s.values.power_on!.value === true
        setValue(s, 'power', on ? jitter(180 + (i % 5) * 110, 25) : 0)
        setValue(s, 'voltage', jitter(228.5, 2))
      }
    })
    for (const id of ids) {
      for (const [property, v] of Object.entries(device(t, id).values)) {
        if (typeof v.value !== 'number' && v.quality !== 'bad') continue
        const key = `${id}.${property}`
        const list = history.get(key) ?? Array.from({ length: HISTORY - 1 }, (_, i) => (typeof v.value === 'number' ? Math.round(v.value * (1 + 0.05 * Math.sin(i / 7) + (rand() - 0.5) * 0.02) * 100) / 100 : null))
        list.push(v.quality === 'bad' ? null : (v.value as number))
        history.set(key, list.slice(-HISTORY))
      }
    }
  }

  function alarms(t: TenantData, site: Site): LiveAlarm[] {
    const names = new Map(site.devices.map((d) => [d.id, speak(d.name)]))
    const found: LiveAlarm[] = t.alarms
      .filter((a) => names.has(a.device_id) && !a.acknowledged)
      .map((a) => ({ id: a.id, deviceId: a.device_id, deviceName: names.get(a.device_id)!, title: speak(a.title), level: a.level === 'critical' ? ('critical' as const) : ('warning' as const), since: Date.parse(a.started_at) }))
    const add = (id: string, key: string, title: string, level: LiveAlarm['level']) =>
      found.push({ id: `${id}-${key}`, deviceId: id, deviceName: names.get(id)!, title: speak(title), level, since: Date.parse(ago(4)) })
    for (const d of site.devices) {
      const s = device(t, d.id)
      if (s.values.fault?.value === true) add(d.id, 'fault', tx('水泵过载保护动作', 'Pump overload protection tripped'), 'critical')
      if (num(s, 'level') > 4.2) add(d.id, 'level', tx('液位超高', 'Level above the high limit'), 'warning')
      if (/room-3-5$/.test(d.id)) add(d.id, 'hot', tx('配电室温度偏高', 'Switch room running warm'), 'warning')
    }
    return found
  }

  function frameFor(tenant: string, siteId: string, only: Set<string> | null): LiveFrame {
    const t = data(tenant)
    const site = siteOf(t, siteId)
    const wanted = site.devices.filter((d) => !only || only.has(d.id))
    const devices = Object.fromEntries(
      wanted.map((d) => {
        const s = device(t, d.id)
        return [d.id, { online: s.online && !conditions.offline, values: clone(s.values) }]
      }),
    )
    return {
      time: Date.now(),
      devices,
      alarms: alarms(t, site).filter((a) => !only || only.has(a.deviceId)),
      history: Object.fromEntries([...history].filter(([key]) => key.split('.')[0]! in devices).map(([key, list]) => [key, [...list]])),
    }
  }

  function publishCommands(): void {
    for (const l of listeners) l.commands?.(clone(commands))
  }

  function send(command: Command, event: CommandEvent): Command {
    const i = commands.findIndex((c) => c.id === command.id)
    const next = advance(commands[i] ?? command, event, Date.now())
    if (i >= 0) commands[i] = next
    publishCommands()
    return next
  }

  /** The device's side. It runs once: nothing here retries. */
  function deliver(tenant: string, command: Command, result: DemoConditions['nextResult']): void {
    send(command, { type: 'send' })
    const later = (factor: number, run: () => void) => setTimeout(run, tick * factor)
    if (result === 'timeout') return void later(5, () => send(command, { type: 'timeout' }))
    later(0.8, () => {
      if (result === 'rejected') return send(command, { type: 'reject' })
      send(command, { type: 'ack' })
      later(1.2, () => {
        const s = device(data(tenant), command.deviceId)
        const v = s.values[command.property]
        if (v && result === 'ok') {
          v.value = command.value
          v.time = Date.now()
        }
        send(command, { type: 'readback', value: (v?.value ?? false) as number | boolean })
      })
    })
  }

  function run(): void {
    if (conditions.stalled) return
    const done = new Set<string>()
    for (const l of listeners) {
      const t = data(l.tenant)
      const site = siteOf(t, l.siteId)
      if (!done.has(l.siteId) && !conditions.offline) step(t, site)
      done.add(l.siteId)
      l.frame(frameFor(l.tenant, l.siteId, l.only))
    }
  }

  function shared(token: string): { tenant: string; share: Stored['shares'][number] } {
    for (const [tenant, own] of Object.entries(all())) {
      const share = own.shares.find((s) => s.token === token)
      if (!share) continue
      if (Date.parse(share.expiresAt) < Date.now()) throw new ApiError(410, 'scada.share_expired')
      return { tenant, share }
    }
    throw new ApiError(404, 'scada.share_not_found')
  }

  /** One version, one site, and only the devices its roles name. */
  function openShare(token: string): { tenant: string; result: SharedScreen } {
    const { tenant, share } = shared(token)
    const before = requestContext.tenantId
    requestContext.tenantId = tenant
    try {
      const screen = find(share.screenId)
      const version = screen.versions.find((v) => v.number === share.version)
      if (!version) throw new ApiError(404, 'scada.share_not_found')
      const t = data(tenant)
      const site = speak(siteOf(t, share.siteId))
      const used = new Set(Object.values(share.assignments))
      const roles = new Set(version.document.roles.map((r) => r.product))
      return {
        tenant,
        result: {
          name: screen.name,
          version: version.number,
          document: version.document,
          site: { ...site, devices: site.devices.filter((d) => used.has(d.id)) },
          assignments: share.assignments,
          products: speak(products(t)).filter((p) => roles.has(p.key)),
          expiresAt: share.expiresAt,
        },
      }
    } finally {
      requestContext.tenantId = before
    }
  }

  const service: ScadaService = {
    async list(categories) {
      return screens().filter((s) => s.categories.some((c) => categories.includes(c))).map((s) => find(s.id))
    },
    async get(id) {
      return find(id)
    },
    async create(categories, kind, name) {
      mayEdit()
      const id = `screen-${serial++}`
      return put({ id, name, categories, draft: emptyDocument(kind), dirty: true, updatedAt: ago(0), versions: [], assignments: {} })
    },
    async saveDraft(id, name, document) {
      mayEdit()
      if (validate(document, symbolOf).length) throw new ApiError(422, 'request.validation_failed')
      const screen = find(id)
      const latest = screen.versions.at(-1)
      const dirty = !latest || JSON.stringify(latest.document) !== JSON.stringify(document)
      return put({ ...screen, name: name.trim() || screen.name, draft: clone(document), dirty, updatedAt: ago(0) })
    },
    async publish(id) {
      mayEdit()
      return put(publish(find(id), ago(0)))
    },
    async duplicate(id, name) {
      mayEdit()
      const source = find(id)
      return put({ id: `screen-${serial++}`, name, categories: source.categories, draft: clone(source.draft), dirty: true, updatedAt: ago(0), versions: [], assignments: clone(source.assignments) })
    },
    async remove(id) {
      mayEdit()
      const tenant = data().tenant.id
      const own = stored(tenant)
      keep(tenant, { screens: own.screens.filter((s) => s.id !== id), removed: [...own.removed, id], shares: own.shares.filter((s) => s.screenId !== id) })
    },
    async reset() {
      storage?.removeItem(STORAGE_KEY)
    },
    async assign(id, siteId, role, deviceId) {
      mayEdit()
      const screen = find(id)
      const chosen = { ...screen.assignments[siteId] }
      if (deviceId) chosen[role] = deviceId
      else delete chosen[role]
      return put({ ...screen, assignments: { ...screen.assignments, [siteId]: chosen } })
    },
    async context(categories) {
      const t = data()
      return speak({ products: products(t, categories), sites: sites(t, categories) })
    },

    async shares(screenId) {
      return stored(data().tenant.id).shares.filter((s) => s.screenId === screenId)
    },
    async createShare({ screenId, version, siteId, hours, embedOrigins }) {
      mayEdit()
      const screen = find(screenId)
      const published = screen.versions.find((v) => v.number === version)
      if (!published) throw new ApiError(422, 'scada.share_needs_version')
      if (!(hours > 0 && hours <= 24 * 90)) throw new ApiError(422, 'request.validation_failed')
      if (embedOrigins.some((o) => !/^https?:\/\/[A-Za-z0-9.-]+(:\d+)?$/.test(o))) throw new ApiError(422, 'scada.bad_origin')
      const t = data()
      const bytes = crypto.getRandomValues(new Uint8Array(16))
      const share = {
        token: [...bytes].map((b) => b.toString(16).padStart(2, '0')).join(''),
        screenId, version, siteId, embedOrigins,
        createdAt: ago(0),
        expiresAt: ago(-60 * hours),
        // Fixed now: whoever holds the link cannot point it at other devices.
        assignments: resolveRoles(published.document.roles, siteOf(t, siteId), screen.assignments[siteId]).devices,
      }
      const own = stored(t.tenant.id)
      keep(t.tenant.id, { ...own, shares: [...own.shares, share] })
      return share
    },
    async revokeShare(token) {
      mayEdit()
      const tenant = data().tenant.id
      const own = stored(tenant)
      keep(tenant, { ...own, shares: own.shares.filter((s) => s.token !== token) })
    },
    async openShare(token) {
      return openShare(token).result
    },

    async subscribe(siteId, onFrame, onCommands, shareToken) {
      let tenant = tenantId()
      let only: Set<string> | null = null
      if (shareToken) {
        const opened = openShare(shareToken)
        tenant = opened.tenant
        siteId = opened.result.site.id
        only = new Set(Object.values(opened.result.assignments))
      }
      const listener = { tenant, siteId, only, frame: onFrame, commands: shareToken ? null : onCommands }
      const t = data(tenant)
      step(t, siteOf(t, siteId))
      listeners.add(listener)
      timer ??= setInterval(run, tick)
      onFrame(frameFor(tenant, siteId, only))
      listener.commands?.(clone(commands))
      return {
        stop() {
          listeners.delete(listener)
          if (!listeners.size) {
            clearInterval(timer)
            timer = undefined
          }
        },
      }
    },

    async control(input) {
      const tenant = tenantId()
      const t = data()
      const site = speak(siteOf(t, input.siteId))
      const target = site.devices.find((d) => d.id === input.deviceId)
      if (!target) throw new ApiError(404, 'resource.not_found')
      const product = products(t).find((p) => p.key === target.product)!
      const property = speak(product.properties.find((p) => p.id === input.property))
      const state = device(t, target.id)
      const current = state.values[input.property]
      const online = state.online && !conditions.offline
      const verdict = checkControl({
        shared: false,
        permission: conditions.permission,
        property,
        value: input.value,
        online,
        offlinePolicy: input.offline,
        encrypted: conditions.encrypted,
        allowUnencrypted: conditions.optIn,
        currentQuality: !current || current.quality === 'bad' ? 'bad' : Date.now() - current.time > 15_000 ? 'stale' : current.quality,
      })
      let command: Command = {
        id: `cmd-${serial++}`,
        deviceId: target.id,
        deviceName: target.name,
        siteName: site.name,
        property: input.property,
        propertyName: property?.name ?? input.property,
        unit: property?.unit ?? '',
        value: input.value,
        previous: current?.value ?? null,
        readback: null,
        phase: 'selected',
        reason: null,
        actor: speak(tx('管理后台 · 画面', 'Console · screen')),
        log: [{ phase: 'selected', at: Date.now() }],
      }
      commands.unshift(command)
      command = send(command, { type: 'confirm' })
      if (!verdict.ok) return send(command, { type: 'refuse', reason: verdict.reason })
      if (!verdict.queue) {
        const result = conditions.nextResult
        conditions.nextResult = 'ok'
        deliver(tenant, command, result)
        return commands.find((c) => c.id === command.id)!
      }
      command = send(command, { type: 'queue' })
      setTimeout(() => send(command, { type: 'expire' }), input.queueMinutes * 60_000)
      return command
    },
    async cancel(commandId) {
      const command = commands.find((c) => c.id === commandId)
      if (command) send(command, { type: 'cancel' })
    },
    async conditions() {
      return { ...conditions }
    },
    async setConditions(patch) {
      const back = conditions.offline && patch.offline === false
      Object.assign(conditions, patch)
      // A queued command goes out once, when the device is reachable again.
      if (back) for (const c of commands.filter((c) => c.phase === 'queued' && !isFinal(c.phase))) deliver(tenantId(), c, 'ok')
      return { ...conditions }
    },
  }
  return service
}
