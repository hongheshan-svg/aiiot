// An in-memory admin API with small delays, able to fail on purpose.
import { sampleValue } from '@/derive/model'
import { requestContext } from '../context'
import { ApiError, type Services } from '../services'
import type {
  Agent,
  AgentInput,
  Capability,
  Device,
  Display,
  DeviceEvent,
  Id,
  NewProduct,
  PendingCommand,
  Product,
  AlarmRule,
  AlarmRuleInput,
  UpgradeStatus,
} from '../types'
import { accountOf } from './access'
import { catalog } from './catalog'
import { lazyService } from '../lazyService'
import { metrics, reportsOf, siteTree, summarise, summaryMap } from './insight'
import { scenario } from './scenario'
import { ago, random, seed, users, type TenantData } from './seed'
import { localize } from './text'

export function createFakeServices(options: { delay?: number } = {}): Services {
  const failedOnce = new Set<string>()
  const tenants = seed()
  const delay = options.delay ?? 180
  let nextId = 1
  const rules = new Map<Id, AlarmRule[]>()
  const rulesOfTenant = (): AlarmRule[] => {
    let found = rules.get(data().tenant.id)
    if (!found) rules.set(data().tenant.id, (found = []))
    return found
  }
  const SESSION_KEY = 'aiiot.admin.demo-user'
  const storage = typeof sessionStorage === 'undefined' ? undefined : sessionStorage
  const newId = (prefix: string) => `${prefix}-new-${nextId++}`
  const accounts = users.map((u) => accountOf(u, ago(60 * 24 * 200)))
  let signedIn = ''
  const me = () => accounts.find((a) => a.id === signedIn) ?? accounts[0]!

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

  function command(d: Device, kind: PendingCommand['kind'], args: PendingCommand['args'], service?: string): PendingCommand {
    const entry: PendingCommand = {
      id: newId('cmd'),
      device_id: d.id,
      kind,
      service,
      args,
      outcome: reachable(d) ? 'applied' : 'queued',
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

  /** Devices get plausible values for new properties and lose removed ones. */
  function fillReports(product: Product): void {
    const t = data()
    for (const d of t.devices) {
      if (d.product_id !== product.id || d.status === 'inactive') continue
      const old = t.reports.get(d.id) ?? []
      const time = ago(d.online ? 0.2 : 190)
      t.reports.set(d.id, product.thing_model.properties.map((p) =>
        old.find((r) => r.property_id === p.id) ??
        { property_id: p.id, value: sampleValue(p, `${d.id}.${p.id}`), quality: d.online ? 'good' : 'uncertain', device_time: time, received_at: time, backfill: false },
      ))
    }
  }

  function createProduct(input: NewProduct): Product {
    const t = data()
    const name = input.name.trim()
    if (!name || !input.category) throw new ApiError(422, 'request.validation_failed')
    if (t.products.some((p) => localize(p.name, requestContext.locale) === name)) throw new ApiError(409, 'product.name_taken')
    if (!t.categories.some((c) => c.key === input.category)) {
      const known = tenants.flatMap((x) => x.categories).find((c) => c.key === input.category)
      const fresh = input.new_category
      if (!known && !fresh) throw new ApiError(422, 'request.validation_failed')
      t.categories.push(known ?? { key: input.category, ...fresh! })
    }
    const id = newId('prd')
    const product: Product = {
      id, key: id, name, category: input.category, protocol: input.protocol, capabilities: input.capabilities,
      provisioning: input.provisioning, require_proof: false, allow_plaintext_control: false, thing_model: input.thing_model ?? structuredClone(catalog.suggested?.[input.category] ?? { properties: [], events: [], services: [] }),
      presentation: input.presentation,
      protocol_config: null, default_agent_id: null, board_types: [], status: 'active',
      check_in_url: `https://iot.example.com/d/${id}/${input.protocol}/check-in`, device_count: 0, created_at: ago(0),
    }
    t.products.push(product)
    // Two sample devices, so that the new console has something to show.
    for (let n = 1; n <= 2; n++) {
      const serial = `DEMO-${id}-${n}`
      const d: Device = {
        id: `${id}-d${n}`, product_id: id, device_key: serial.toLowerCase(), serial_number: serial,
        name: `${name} ${n}`, status: 'active', online: n === 1, link_encrypted: n === 1 ? true : null, answering: null, last_seen_at: ago(n === 1 ? 0.2 : 190),
        firmware_version: '1.0.0', board_type: '', ip: n === 1 ? '198.51.100.200' : '', activated_at: ago(5), agent_id: null, language: '',
        parent_id: null, address: '', group_id: null, owner_label: '', child_count: 0,
      }
      t.devices.unshift(d)
      product.device_count++
    }
    fillReports(product)
    return product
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

  function saveRule(input: AlarmRuleInput, id?: Id): AlarmRule {
    const rule = { ...input, id: id ?? newId('rule'), clear_threshold: input.clear_threshold ?? input.threshold }
    const all = rulesOfTenant()
    const at = all.findIndex((r) => r.id === id)
    if (at >= 0) all[at] = rule
    else all.push(rule)
    return rule
  }

  let loaded: Promise<ReturnType<typeof import('./operations').createOperations>> | undefined
  const operations = () =>
    (loaded ??= import('./operations').then(({ createOperations }) =>
      createOperations({ data, can: (code) => me().permissions.includes(code), read, write, newId }),
    ))
  const displays = new Map<Id, Display>()

  return {
    features: {
      lineFigures: true, agents: true, collection: true, firmware: true, events: true,
      ownership: true, newKind: true, extendedFilters: true,
      deviceSorts: ['name', 'last_seen', 'last_conversation', 'learning_time'], sampleScreens: false,
    },
    // Loaded when a screen page first asks, to keep the rest of the console small.
    scada: lazyService(async () => (await import('./scada')).createFakeScada(tenants)),
    admin: lazyService(async () => (await import('./admin')).createFakeAdmin({ tenants, accounts, me, read, write })),
    auth: {
      async login(username, password) {
        await new Promise((resolve) => setTimeout(resolve, delay))
        const user = users.find((u) => u.username === username.trim() || u.email === username.trim())
        if (!user || !password) throw new ApiError(422, 'auth.invalid_credentials')
        storage?.setItem(SESSION_KEY, user.username)
        signedIn = user.id
        return { user: { ...user } }
      },
      logout: async () => storage?.removeItem(SESSION_KEY),
      async restore() {
        const user = users.find((u) => u.username === storage?.getItem(SESSION_KEY))
        if (!user) return null
        signedIn = user.id
        return { user: { ...user } }
      },
      setLocale: async () => {},
      onExpired: () => {},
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
                permissions: me().permissions,
                may_set_vendor_address: me().role === 'platform_admin',
                capabilities: [...new Set<Capability>(t.products.flatMap((p) => p.capabilities))],
                provisioning: [...new Set(t.products.map((p) => p.provisioning))],
                categories: t.categories.flatMap((c) => {
                  const own = t.products.filter((p) => p.category === c.key)
                  return own.length
                    ? [{ ...c, capabilities: [...new Set(own.flatMap((p) => p.capabilities))], provisioning: [...new Set(own.map((p) => p.provisioning))] }]
                    : []
                }),
              },
              requestContext.locale,
            ),
          )
        }),
    },
    lines: { metrics: (categories) => read('lines.metrics', () => metrics(data(), categories, scenario.empty, requestContext.locale)) },
    alarms: {
      list: (categories, options) =>
        read('alarms.list', () =>
          listOf(data().alarms).filter((a) => (options?.all || a.active) && (!categories || categories.includes(a.category))),
        ),
      rules: (categories) =>
        read('alarms.rules', () => {
          const mine = new Set(data().products.filter((p) => categories.includes(p.category)).map((p) => p.id))
          return listOf(rulesOfTenant()).filter((r) => mine.has(r.product_id))
        }),
      createRule: (input) => write('alarms.createRule', () => saveRule(input)),
      updateRule: (id, input) => write('alarms.updateRule', () => saveRule(input, id)),
      removeRule: (id) =>
        write('alarms.removeRule', () => {
          rules.set(data().tenant.id, rulesOfTenant().filter((r) => r.id !== id))
        }),
      acknowledge: (id) =>
        write('alarms.acknowledge', () => {
          const alarm = data().alarms.find((a) => a.id === id)
          if (!alarm) throw new ApiError(404, 'resource.not_found')
          alarm.acknowledged = true
        }),
    },
    catalog: { get: () => read('catalog.get', () => catalog) },
    categories: {
      list: async () => (await operations()).categories.list(),
      create: async (input) => (await operations()).categories.create(input),
      update: async (id, input) => (await operations()).categories.update(id, input),
      remove: async (id) => (await operations()).categories.remove(id),
    },
    devices: {
      list: (query) =>
        read('devices.list', () => {
          const groups = query.group_id ? (query.include_subgroups ? subtree(query.group_id) : new Set([query.group_id])) : null
          const needle = query.search?.trim().toLowerCase()
          const t = data()
          const wanted = query.categories
            ? new Set(t.products.filter((p) => query.categories!.includes(p.category)).map((p) => p.id))
            : null
          let all = listOf(t.devices).filter((d) => {
            if (wanted && !wanted.has(d.product_id)) return false
            if (query.agent_id && (d.agent_id ?? findProduct(d.product_id).default_agent_id) !== query.agent_id) return false
            if (query.bound !== undefined && !!d.owner_label !== query.bound) return false
            if (query.firmware && d.firmware_version !== query.firmware) return false
            if (query.low_battery) {
              const battery = summarise(t, d).values.battery?.value
              if (typeof battery !== 'number' || battery >= 20) return false
            }
            if (query.product_id && d.product_id !== query.product_id) return false
            if (query.status && d.status !== query.status) return false
            if (query.online !== undefined && d.online !== query.online) return false
            if (groups && !(d.group_id && groups.has(d.group_id))) return false
            if (query.parent_id && d.parent_id !== query.parent_id) return false
            if (query.include_sub_devices === false && d.parent_id) return false
            if (query.behind_gateway && !d.parent_id) return false
            if (query.answering !== undefined && d.answering !== query.answering) return false
            if (query.ungrouped !== undefined && !d.group_id !== query.ungrouped) return false
            if (query.alarm) {
              const found = t.alarms.filter((a) => a.active && a.device_id === d.id)
              if (query.alarm === 'none' ? found.length : !found.some((a) => query.alarm === 'any' || (query.alarm === 'unacknowledged' ? !a.acknowledged : a.level === query.alarm))) return false
            }
            if (needle) {
              const text = [localize(d.name, requestContext.locale), d.serial_number, d.device_key, d.owner_label]
              if (!text.some((v) => v.toLowerCase().includes(needle))) return false
            }
            return true
          })
          if (query.sort) {
            const keys = new Map<Id, number | string>()
            const key = (d: Device): number | string => {
              if (query.sort === 'name') return localize(d.name, requestContext.locale)
              if (query.sort === 'last_seen') return d.last_seen_at ? Date.parse(d.last_seen_at) : 0
              const summary = summarise(t, d)
              return query.sort === 'learning_time' ? (summary.learning_minutes_today ?? 0) : summary.last_conversation_at ? Date.parse(summary.last_conversation_at) : 0
            }
            for (const d of all) keys.set(d.id, key(d))
            all = [...all].sort((a, b) =>
              query.sort === 'name'
                ? String(keys.get(a.id)).localeCompare(String(keys.get(b.id)), requestContext.locale)
                : Number(keys.get(b.id)) - Number(keys.get(a.id)),
            )
          }
          const start = Number(query.cursor || 0)
          const limit = Math.min(Math.max(query.limit, 1), 100)
          const items = all.slice(start, start + limit)
          return { items, next_cursor: start + limit < all.length ? String(start + limit) : '', total: all.length }
        }),
      async get(id) {
        const { detailOf } = await import('./tools')
        const { heldBy } = await import('./operations')
        return read('devices.get', () => {
          const d = findDevice(id)
          const online = data().devices.filter((x) => x.parent_id === id && x.online).length
          return { ...detailOf(findProduct(d.product_id), d), bound: !d.parent_id && !!heldBy(data(), d), children_online: online }
        })
      },
      groups: () =>
        read('devices.groups', () => {
          const t = data()
          return listOf(t.groups).map((g) => {
            const ids = subtree(g.id)
            const own = t.devices.filter((d) => d.group_id === g.id).length
            return { ...g, device_count: own, subtree_device_count: t.devices.filter((d) => d.group_id && ids.has(d.group_id)).length }
          })
        }),
      update: (id, patch) => write('devices.update', () => Object.assign(findDevice(id), patch)),
      createGroup: (name, parentId) =>
        write('devices.createGroup', () => {
          data().groups.push({ id: newId('grp'), parent_id: parentId, name, device_count: 0 })
        }),
      renameGroup: (id, name) =>
        write('devices.renameGroup', () => {
          Object.assign(data().groups.find((g) => g.id === id) ?? {}, { name })
        }),
      removeGroup: (id) =>
        write('devices.removeGroup', () => {
          const t = data()
          if (t.groups.some((g) => g.parent_id === id) || t.devices.some((d) => d.group_id === id)) throw new ApiError(409, 'group.not_empty')
          t.groups = t.groups.filter((g) => g.id !== id)
        }),
      moveToGateway: (id, parentId, address, confirm) =>
        write('devices.moveToGateway', () => {
          const d = findDevice(id)
          const holder = d.parent_id ? findDevice(d.parent_id).owner_label : d.owner_label
          const next = parentId ? findDevice(parentId).owner_label : d.owner_label
          if (holder && holder !== next) {
            if (confirm !== d.device_key) throw new ApiError(409, 'device.bound')
            d.owner_label = ''
          }
          if (d.parent_id) findDevice(d.parent_id).child_count--
          if (parentId) findDevice(parentId).child_count++
          return Object.assign(d, { parent_id: parentId, address, answering: parentId ? true : null })
        }),
      summaries: (ids) => read('devices.summaries', () => summaryMap(data(), ids)),
      tree: (query) => read('devices.tree', () => (scenario.empty ? [] : siteTree(data(), query, requestContext.locale))),
      reset: async (...args) => (await operations()).devices.reset(...args),
      remove: async (...args) => (await operations()).devices.remove(...args),
      createClaimCode: async (...args) => (await operations()).devices.createClaimCode(...args),
      createClaimCodes: async (...args) => (await operations()).devices.createClaimCodes(...args),
      revokeClaimCode: async (id) => (await operations()).devices.revokeClaimCode(id),
      import: async (...args) => (await operations()).devices.import(...args),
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
          const serial = (input.serial_number || input.device_key || '').trim()
          if (!serial) throw new ApiError(422, 'device.serial_required')
          if (!/^[A-Za-z0-9_-]{4,32}$/.test(serial)) throw new ApiError(422, 'device.serial_invalid')
          if (t.devices.some((d) => d.product_id === p.id && d.serial_number === serial)) throw new ApiError(409, 'device.serial_taken')
          const d: Device = {
            id: newId('dev'), product_id: p.id, device_key: input.device_key || serial.toLowerCase(), serial_number: serial,
            name: input.name.trim() || serial, status: 'inactive', online: false, answering: null, last_seen_at: null,
            link_encrypted: null, firmware_version: '', board_type: '', ip: '', activated_at: null, agent_id: null, language: '',
            parent_id: input.parent_id ?? null, address: input.address ?? '', group_id: input.group_id, owner_label: '', child_count: 0,
          }
          t.devices.unshift(d)
          p.device_count++
          return d
        }),
      properties: (id) => read('devices.properties', () => reportsOf(data(), findDevice(id))),
      async data(id) {
        const { failedOf } = await import('./tools')
        return read('devices.data', () => ({ reports: reportsOf(data(), findDevice(id)), failed: failedOf(id) }))
      },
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
      commands: (id) => read('devices.commands', () => ({ items: data().commands.filter((c) => c.device_id === id), next_cursor: '' })),
      setProperty: (id, propertyId, value) =>
        write('devices.setProperty', () => {
          const d = findDevice(id)
          const spec = findProduct(d.product_id).thing_model.properties.find((p) => p.id === propertyId)
          if (!spec || spec.access !== 'rw') throw new ApiError(422, 'device.property_read_only')
          const number = Number(value)
          if ((spec.type === 'int' || spec.type === 'float') && (value === '' || Number.isNaN(number) || (spec.type === 'int' && !Number.isInteger(number)) || (spec.min !== undefined && number < spec.min) || (spec.max !== undefined && number > spec.max))) {
            throw new ApiError(422, 'device.value_out_of_range')
          }
          const entry = command(d, 'set_property', [{ name: propertyId, value: String(value) }])
          const report = data().reports.get(id)?.find((r) => r.property_id === propertyId)
          if (report && entry.outcome === 'applied') {
            report.value = value
            report.device_time = report.received_at = ago(0)
          }
          return entry
        }),
      invoke: (id, serviceId, args) =>
        write('devices.invoke', () => {
          const entry = command(findDevice(id), 'invoke_service', Object.entries(args).map(([name, v]) => ({ name, value: JSON.stringify(v) })), serviceId)
          if (serviceId === 'self.get_device_status' && entry.outcome === 'applied') entry.result = { audio_speaker: { volume: 60 }, screen: { brightness: 75 }, battery: { level: 82 } }
          return entry
        }),
      cancelCommand: (_deviceId, commandId) =>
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
          const pending = t.commands.some((c) => c.device_id === id && c.service === 'upgrade' && c.outcome === 'queued')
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
            const entry = command(d, 'invoke_service', [{ name: 'version', value: latest.version }], 'upgrade')
            entry.outcome = 'queued'
          }
        }),
      learningItems: (id) => read('devices.learningItems', () => listOf(data().learning.get(id) ?? [])),
      removeLearningItem: (itemId) =>
        write('devices.removeLearningItem', () => {
          for (const [key, items] of data().learning) data().learning.set(key, items.filter((i) => i.id !== itemId))
        }),
    },
    products: {
      list: () => read('products.list', () => listOf(data().products)),
      get: (id) => read('products.get', () => findProduct(id)),
      create: (input) => write('products.create', () => createProduct(input)),
      updateThingModel: (id, model, presentation) =>
        write('products.updateThingModel', () => {
          const product = Object.assign(findProduct(id), { thing_model: model }, presentation && { presentation })
          fillReports(product)
          return product
        }),
      async applyDefaults(id) {
        const tools = await import('./tools')
        return write('products.applyDefaults', () => {
          const product = findProduct(id)
          const added = tools.applyDefaults(product, catalog.suggested?.[product.category])
          fillReports(product)
          return added
        })
      },
      updatePresentation: (id, presentation) =>
        write('products.updatePresentation', () => Object.assign(findProduct(id), { presentation })),
      display: (id) => read('products.display', () => structuredClone(displays.get(findProduct(id).id) ?? {})),
      setDisplay: (id, display) =>
        write('products.setDisplay', () => {
          displays.set(findProduct(id).id, structuredClone(display))
          return display
        }),
      update: (id, { protocol_config, ...patch }) =>
        write('products.update', () =>
          Object.assign(findProduct(id), patch, protocol_config && { protocol_config: { kind: 'raw', value: protocol_config } }),
        ),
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
