// An in-memory admin API with small delays, able to fail on purpose.
import { requestContext } from '../context'
import { ApiError, type Services } from '../services'
import type {
  Agent,
  AgentInput,
  Capability,
  Device,
  DeviceEvent,
  Id,
  Overview,
  PendingCommand,
  Product,
  UpgradeStatus,
} from '../types'
import { scenario } from './scenario'
import { ago, random, seed, users, type TenantData } from './seed'
import { localize, tx } from './text'

export function createFakeServices(options: { delay?: number } = {}): Services {
  const failedOnce = new Set<string>()
  const tenants = seed()
  const delay = options.delay ?? 180
  let nextId = 1
  const newId = (prefix: string) => `${prefix}-new-${nextId++}`

  function data(): TenantData {
    const found = tenants.find((t) => t.tenant.id === requestContext.tenantId)
    if (!found) throw new ApiError(401, 'auth.unauthorized')
    return found
  }

  async function answer<T>(key: string, write: boolean, run: () => T): Promise<T> {
    const wait = scenario.slow ? 4000 : delay
    if (wait > 0) await new Promise((resolve) => setTimeout(resolve, wait))
    if (scenario.fail === 'always' || (scenario.fail === 'once' && !write && !failedOnce.has(key))) {
      failedOnce.add(key)
      throw new ApiError(503, 'server.unavailable')
    }
    return localize(run(), requestContext.locale)
  }
  const read = <T>(key: string, run: () => T) => answer(key, false, run)
  const write = <T>(key: string, run: () => T) => answer(key, true, run)

  const findDevice = (id: Id): Device => {
    const d = data().devices.find((x) => x.id === id)
    if (!d) throw new ApiError(404, 'resource.not_found')
    return d
  }
  const findProduct = (id: Id): Product => {
    const p = data().products.find((x) => x.id === id)
    if (!p) throw new ApiError(404, 'resource.not_found')
    return p
  }
  const listOf = <T>(items: T[]): T[] => (scenario.empty ? [] : items)

  /** A group's devices include those of its sub-groups. */
  function subtree(id: Id): Set<Id> {
    const ids = new Set([id])
    for (const g of data().groups) if (g.parent_id && ids.has(g.parent_id)) ids.add(g.id)
    return ids
  }

  /** Offline, silent on the bus, or behind an offline gateway: commands wait. */
  function reachable(d: Device): boolean {
    if (d.parent_id) return findDevice(d.parent_id).online && d.answering !== false
    return d.online
  }

  function command(d: Device, kind: PendingCommand['kind'], target: string, argument: string): PendingCommand {
    const entry: PendingCommand = {
      id: newId('cmd'),
      device_id: d.id,
      kind,
      target,
      argument,
      state: reachable(d) ? 'succeeded' : 'queued',
      created_at: ago(0),
      expires_at: ago(-60 * 24),
    }
    data().commands.unshift(entry)
    return entry
  }

  function events(d: Device): DeviceEvent[] {
    const rand = random(d.id.length * 97 + d.id.charCodeAt(d.id.length - 1))
    const p = findProduct(d.product_id)
    const samples: [DeviceEvent['type'], string][] = []
    for (const prop of p.thing_model.properties.slice(0, 3)) samples.push(['property', `${prop.id} = ${data().reports.get(d.id)?.find((r) => r.property_id === prop.id)?.value ?? '—'}`])
    for (const s of p.thing_model.services.slice(0, 2)) samples.push(['command', `${s.id} → ok`])
    if (p.capabilities.includes('voice')) samples.push(['message', '{"type":"listen","state":"start"}'], ['message', '{"type":"tts","state":"stop"}'])
    samples.push(['online', d.ip || d.address])
    const start = d.online ? 0.1 : 200
    return Array.from({ length: d.status === 'inactive' ? 0 : 14 }, (_, i) => {
      const [type, detail] = samples[Math.floor(rand() * samples.length)]!
      return { id: `ev-${d.id}-${i}`, time: ago(start + i * 1.7), type, device_id: d.id, device_name: d.name, detail }
    })
  }

  function overview(): Overview {
    const t = data()
    const devices = listOf(t.devices)
    const counts = new Map<string, { total: number; online: number }>()
    const category = new Map(t.products.map((p) => [p.id, p.category]))
    for (const d of devices) {
      const c = counts.get(category.get(d.product_id)!) ?? { total: 0, online: 0 }
      c.total++
      if (d.online) c.online++
      counts.set(category.get(d.product_id)!, c)
    }
    const hasVoice = t.products.some((p) => p.capabilities.includes('voice'))
    const rand = random(t.devices.length + 3)
    const scale = hasVoice ? devices.length / 2 : 0
    const trend = Array.from({ length: 14 }, (_, i) => {
      const day = ago(60 * 24 * (13 - i)).slice(0, 10)
      return { day, conversations: Math.round(scale * (0.55 + rand() * 0.5)), photos: Math.round(scale * (0.08 + rand() * 0.12)) }
    })
    const gateway = devices.find((d) => d.id === 'gw-1' || d.id === 'i-gw-1')
    const offline = devices.find((d) => d.id === 'gw-2' || d.id === 'i-gw-4')
    const toy = devices.find((d) => d.id === 'toy-1')
    const silent = devices.find((d) => d.answering === false)
    const recent: DeviceEvent[] = []
    const add = (d: Device | undefined, type: DeviceEvent['type'], detail: string, minutes: number) => {
      if (d) recent.push({ id: `recent-${recent.length}`, time: ago(minutes), type, device_id: d.id, device_name: d.name, detail })
    }
    add(toy, 'message', tx('开始了一段对话', 'Started a conversation'), 12)
    add(gateway, 'alarm', tx('A 相电压超过 242 V', 'Phase A voltage above 242 V'), 26)
    add(silent, 'offline', tx('总线上不应答', 'No answer on the bus'), 47)
    add(offline, 'offline', tx('网关离线', 'Gateway went offline'), 190)
    add(gateway, 'command', tx('时间同步成功', 'Clock synced'), 300)
    const alarms: Overview['open_alarms'] = []
    if (offline) alarms.push({ id: 'al-1', device_id: offline.id, device_name: offline.name, title: tx('网关离线超过 3 小时', 'Gateway offline for over 3 hours'), level: 'critical', started_at: ago(190), acknowledged: false })
    if (silent) alarms.push({ id: 'al-2', device_id: silent.id, device_name: silent.name, title: tx('仪表不应答', 'Meter not answering'), level: 'warning', started_at: ago(47), acknowledged: false })
    if (gateway) alarms.push({ id: 'al-3', device_id: gateway.id, device_name: gateway.name, title: tx('A 相电压偏高', 'Phase A voltage high'), level: 'warning', started_at: ago(26), acknowledged: true })
    return {
      by_category: [...counts].map(([c, v]) => ({ category: c, ...v })),
      conversations_today: trend[trend.length - 1]!.conversations,
      open_alarms: alarms,
      trend: devices.length ? trend : [],
      recent_events: recent,
    }
  }

  function saveAgent(input: AgentInput, id?: Id): Agent {
    const t = data()
    const name = input.name.trim()
    if (!name || !input.persona_prompt.trim()) throw new ApiError(422, 'request.validation_failed')
    if (t.agents.some((a) => a.id !== id && localize(a.name, requestContext.locale) === name)) {
      throw new ApiError(409, 'agent.name_taken')
    }
    const existing = id ? t.agents.find((a) => a.id === id) : undefined
    if (id && !existing) throw new ApiError(404, 'resource.not_found')
    if (existing) return Object.assign(existing, input, { name })
    const agent: Agent = { ...input, name, id: newId('ag'), is_template: true, default_for: [] }
    t.agents.push(agent)
    return agent
  }

  const withDefaults = (a: Agent): Agent => ({
    ...a,
    default_for: data().products.filter((p) => p.default_agent_id === a.id).map((p) => p.name),
  })

  return {
    auth: {
      async login(username, password) {
        await new Promise((resolve) => setTimeout(resolve, delay))
        const user = users.find((u) => u.username === username.trim() || u.email === username.trim())
        if (!user || !password) throw new ApiError(422, 'auth.invalid_credentials')
        return { user: { ...user } }
      },
      logout: async () => {},
    },
    tenants: {
      // Neither of these fails or lags on purpose: without them there is no
      // frame to show the other states in.
      list: async () => localize(tenants.map((t) => t.tenant), requestContext.locale),
      context: () =>
        new Promise((resolve) => {
          const t = data()
          resolve(
            localize(
              {
                tenant: t.tenant,
                brand: t.brand,
                capabilities: [...new Set<Capability>(t.products.flatMap((p) => p.capabilities))],
                provisioning: [...new Set(t.products.map((p) => p.provisioning))],
              },
              requestContext.locale,
            ),
          )
        }),
    },
    overview: { get: () => read('overview', overview) },
    devices: {
      list: (query) =>
        read('devices.list', () => {
          const groups = query.group_id ? subtree(query.group_id) : null
          const needle = query.search?.trim().toLowerCase()
          const all = listOf(data().devices).filter((d) => {
            if (query.product_id && d.product_id !== query.product_id) return false
            if (query.status && d.status !== query.status) return false
            if (query.online !== undefined && d.online !== query.online) return false
            if (groups && !(d.group_id && groups.has(d.group_id))) return false
            if (query.parent_id && d.parent_id !== query.parent_id) return false
            if (query.include_sub_devices === false && d.parent_id) return false
            if (needle) {
              const text = [localize(d.name, requestContext.locale), d.serial_number, d.device_key, d.owner_label]
              if (!text.some((v) => v.toLowerCase().includes(needle))) return false
            }
            return true
          })
          const start = Number(query.cursor || 0)
          const limit = Math.min(Math.max(query.limit, 1), 100)
          const items = all.slice(start, start + limit)
          return { items, next_cursor: start + limit < all.length ? String(start + limit) : '', total: all.length }
        }),
      get: (id) => read('devices.get', () => findDevice(id)),
      groups: () =>
        read('devices.groups', () => {
          const t = data()
          return listOf(t.groups).map((g) => {
            const ids = subtree(g.id)
            return { ...g, device_count: t.devices.filter((d) => d.group_id && ids.has(d.group_id)).length }
          })
        }),
      update: (id, patch) => write('devices.update', () => Object.assign(findDevice(id), patch)),
      remove: (ids) =>
        write('devices.remove', () => {
          const t = data()
          // Removing a gateway removes what hangs under it.
          const gone = new Set(ids)
          for (const d of t.devices) if (d.parent_id && gone.has(d.parent_id)) gone.add(d.id)
          for (const d of t.devices) {
            if (gone.has(d.id)) findProduct(d.product_id).device_count--
            if (gone.has(d.id) && d.parent_id && !gone.has(d.parent_id)) findDevice(d.parent_id).child_count--
          }
          t.devices = t.devices.filter((d) => !gone.has(d.id))
        }),
      setStatus: (ids, status) =>
        write('devices.setStatus', () => {
          for (const id of ids) {
            const d = findDevice(id)
            d.status = status
            if (status === 'disabled') d.online = false
          }
        }),
      move: (ids, groupId) =>
        write('devices.move', () => {
          for (const id of ids) findDevice(id).group_id = groupId
        }),
      create: (input) =>
        write('devices.create', () => {
          const t = data()
          const p = findProduct(input.product_id)
          const serial = input.serial_number.trim()
          if (!serial) throw new ApiError(422, 'device.serial_required')
          if (!/^[A-Za-z0-9_-]{4,32}$/.test(serial)) throw new ApiError(422, 'device.serial_invalid')
          if (t.devices.some((d) => d.product_id === p.id && d.serial_number === serial)) throw new ApiError(409, 'device.serial_taken')
          const d: Device = {
            id: newId('dev'), product_id: p.id, device_key: serial.toLowerCase(), serial_number: serial,
            name: input.name.trim() || serial, status: 'inactive', online: false, answering: null, last_seen_at: null,
            firmware_version: '', board_type: '', ip: '', activated_at: null, agent_id: null, language: '',
            parent_id: null, address: '', group_id: input.group_id, owner_label: '', child_count: 0,
          }
          t.devices.unshift(d)
          p.device_count++
          return d
        }),
      async import(productId, groupId, rows) {
        let created = 0
        const errors: { line: number; code: 'device.serial_required' | 'device.serial_taken' | 'device.serial_invalid'; serial: string }[] = []
        for (const [i, row] of rows.entries()) {
          try {
            const t = data()
            const serial = row.serial_number.trim()
            if (!serial) throw new ApiError(422, 'device.serial_required')
            if (!/^[A-Za-z0-9_-]{4,32}$/.test(serial)) throw new ApiError(422, 'device.serial_invalid')
            if (t.devices.some((d) => d.product_id === productId && d.serial_number === serial)) throw new ApiError(409, 'device.serial_taken')
            t.devices.unshift({
              id: newId('dev'), product_id: productId, device_key: serial.toLowerCase(), serial_number: serial,
              name: row.name.trim() || serial, status: 'inactive', online: false, answering: null, last_seen_at: null,
              firmware_version: '', board_type: '', ip: '', activated_at: null, agent_id: null, language: '',
              parent_id: null, address: '', group_id: groupId, owner_label: '', child_count: 0,
            })
            findProduct(productId).device_count++
            created++
          } catch (e) {
            errors.push({ line: i + 2, code: (e as ApiError).code as 'device.serial_taken', serial: row.serial_number })
          }
        }
        return write('devices.import', () => ({ created, errors }))
      },
      properties: (id) =>
        read('devices.properties', () => {
          const d = findDevice(id)
          const reports = data().reports.get(id) ?? []
          // Seeded faults, so that bad and doubtful values can be seen.
          return reports.map((r) => {
            if (id.endsWith('gw-1-m2') && r.property_id === 'current_a') return { ...r, value: null, quality: 'bad' as const }
            if (id.endsWith('gw-1-m2') && r.property_id === 'active_power') return { ...r, quality: 'uncertain' as const, backfill: true }
            return d.answering === false ? { ...r, quality: 'bad' as const } : r
          })
        }),
      history: (id, propertyId, hours) =>
        read('devices.history', () => {
          const d = findDevice(id)
          const report = data().reports.get(id)?.find((r) => r.property_id === propertyId)
          if (!report) return []
          const now = typeof report.value === 'number' ? report.value : typeof report.value === 'boolean' ? Number(report.value) : 18
          const rand = random(id.length * 31 + propertyId.length * 7 + hours)
          const count = 96
          const stop = reachable(d) ? count : count - 12
          return Array.from({ length: count }, (_, i) => {
            const time = ago(((count - 1 - i) * hours * 60) / count)
            // A link outage: no samples for a while.
            const missing = i >= stop || (i > 40 && i < 46)
            const wave = typeof report.value === 'boolean' ? 1 : 1 + 0.06 * Math.sin(i / 9) + (rand() - 0.5) * 0.03
            const value = missing ? null : Math.round(now * wave * 100) / 100
            const quality = i > 60 && i < 64 ? ('uncertain' as const) : ('good' as const)
            return { time, value, quality: missing ? ('bad' as const) : quality }
          })
        }),
      commands: (id) => read('devices.commands', () => data().commands.filter((c) => c.device_id === id)),
      setProperty: (id, propertyId, value) =>
        write('devices.setProperty', () => {
          const d = findDevice(id)
          const spec = findProduct(d.product_id).thing_model.properties.find((p) => p.id === propertyId)
          if (!spec || spec.access !== 'rw') throw new ApiError(422, 'device.property_read_only')
          const number = Number(value)
          if ((spec.type === 'int' || spec.type === 'float') && (!value.trim() || Number.isNaN(number) || (spec.type === 'int' && !Number.isInteger(number)) || (spec.min !== undefined && number < spec.min) || (spec.max !== undefined && number > spec.max))) {
            throw new ApiError(422, 'device.value_out_of_range')
          }
          const entry = command(d, 'set_property', propertyId, value)
          const report = data().reports.get(id)?.find((r) => r.property_id === propertyId)
          if (report && entry.state === 'succeeded') {
            report.value = spec.type === 'bool' ? value === 'true' : spec.type === 'int' || spec.type === 'float' ? number : value
            report.device_time = report.received_at = ago(0)
          }
          return entry
        }),
      invoke: (id, serviceId, argument) =>
        write('devices.invoke', () => command(findDevice(id), 'invoke_service', serviceId, argument)),
      cancelCommand: (commandId) =>
        write('devices.cancelCommand', () => {
          const t = data()
          t.commands = t.commands.filter((c) => c.id !== commandId)
        }),
      events: (id) => read('devices.events', () => events(findDevice(id))),
      upgradeStatus: (id) =>
        read('devices.upgradeStatus', (): UpgradeStatus => {
          const d = findDevice(id)
          const t = data()
          const latest = t.firmware.find((f) => f.product_id === d.product_id)
          const available = latest && latest.version !== d.firmware_version ? latest : null
          const pending = t.commands.some((c) => c.device_id === id && c.target === 'upgrade' && c.state === 'queued')
          return {
            current_version: d.firmware_version,
            available,
            state: pending ? 'pending' : 'none',
            history: d.firmware_version
              ? [
                  { id: 'h1', from_version: '1.0.0', to_version: d.firmware_version, state: 'succeeded', time: ago(60 * 24 * 40) },
                  { id: 'h2', from_version: '1.0.0', to_version: d.firmware_version, state: 'failed', time: ago(60 * 24 * 41) },
                ]
              : [],
          }
        }),
      upgrade: (ids) =>
        write('devices.upgrade', () => {
          for (const id of ids) {
            const d = findDevice(id)
            const latest = data().firmware.find((f) => f.product_id === d.product_id)
            if (!latest || latest.version === d.firmware_version) continue
            const entry = command(d, 'invoke_service', 'upgrade', latest.version)
            entry.state = 'queued'
          }
        }),
      sessions: (id) => read('devices.sessions', () => listOf(data().sessions.get(id) ?? [])),
      messages: (sessionId) => read('devices.messages', () => data().messages.get(sessionId) ?? []),
      learningItems: (id) => read('devices.learningItems', () => listOf(data().learning.get(id) ?? [])),
      removeLearningItem: (itemId) =>
        write('devices.removeLearningItem', () => {
          for (const [key, items] of data().learning) data().learning.set(key, items.filter((i) => i.id !== itemId))
        }),
    },
    products: {
      list: () => read('products.list', () => listOf(data().products)),
      get: (id) => read('products.get', () => findProduct(id)),
      updateThingModel: (id, model) =>
        write('products.updateThingModel', () => Object.assign(findProduct(id), { thing_model: model })),
      update: (id, patch) => write('products.update', () => Object.assign(findProduct(id), patch)),
    },
    agents: {
      list: () => read('agents.list', () => listOf(data().agents).map(withDefaults)),
      voices: () => read('agents.voices', () => data().voices),
      llmProfiles: () => read('agents.llms', () => data().llms),
      create: (input) => write('agents.create', () => withDefaults(saveAgent(input))),
      update: (id, input) => write('agents.update', () => withDefaults(saveAgent(input, id))),
      remove: (id) =>
        write('agents.remove', () => {
          const t = data()
          for (const p of t.products) if (p.default_agent_id === id) p.default_agent_id = null
          for (const d of t.devices) if (d.agent_id === id) d.agent_id = null
          t.agents = t.agents.filter((a) => a.id !== id)
        }),
    },
  }
}
