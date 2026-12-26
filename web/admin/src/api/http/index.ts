// The console's services on top of the admin API (/api/admin/v1). What the API
// does not offer rejects with `console.unavailable`, and `features` keeps the
// pages from asking for it in the first place.
import { buildSites } from '@/derive/sites'
import { pickText } from '@/lib/localized'
import { i18n } from '@/i18n'
import { lazyService } from '../lazyService'
import { ApiError, type Services } from '../services'
import type {
  AdminUser, Alarm, Capability, CategoryInfo, Device, DeviceGroup, DeviceQuery, DeviceSummary, Id, PropertyReport, ProvisioningMode, Tenant,
  WatchEvent,
} from '../types'
import { HttpClient, type ClientOptions } from './client'
import type { Schemas } from './contract'
import {
  alarmFrom, capabilitiesOf, commandFrom, deviceFrom, groupFrom, presentationTo, productFrom, provisioningFrom, provisioningTo, ruleFrom,
  samplesFrom, samplesFromBuckets, thingModelFrom, thingModelTo, valueFrom,
} from './map'

/** How long a fetched record still answers for the same page load. */
const FRESH_MS = 2000
/** The most devices or alarms a tree reads. */
const TREE_MAX = 2000
const RAW_POINTS = 2000
const CHART_BUCKETS = 360

const unavailable = (): Promise<never> => Promise.reject(new ApiError(501, 'console.unavailable'))

/** A tenant's category is named in several languages; the built-in ones by the server. */
const kindName = (c: Schemas['Kind']): string => (c.names ? pickText(c.names, i18n.global.locale.value) : c.name) || c.key

const userFrom = (a: Schemas['Account']): AdminUser => ({
  id: a.id, tenant_id: a.tenant_id ?? null, username: a.username, email: a.email ?? '', role: a.role,
})

function chunks<T>(items: T[], size: number): T[][] {
  return Array.from({ length: Math.ceil(items.length / size) }, (_, i) => items.slice(i * size, (i + 1) * size))
}

export function createHttpServices(options: ClientOptions = {}): Services {
  const client = new HttpClient(options)
  const fetched = new Map<Id, { at: number; dto: Schemas['Device'] }>()

  const remember = (dto: Schemas['Device']) => {
    fetched.set(dto.id, { at: Date.now(), dto })
    return dto
  }
  const device = async (id: Id) => remember(await client.request('GET /devices/{device_id}', { path: { device_id: id } }))
  const recent = async (id: Id) => {
    const found = fetched.get(id)
    return found && Date.now() - found.at < FRESH_MS ? found.dto : device(id)
  }

  /** Devices behind a gateway need to know whether the gateway is there. */
  async function toDevices(dtos: Schemas['Device'][]): Promise<Device[]> {
    dtos.forEach(remember)
    const own = new Map(dtos.map((d) => [d.id, d.online]))
    const parents = [...new Set(dtos.flatMap((d) => (d.parent_id && !own.has(d.parent_id) ? [d.parent_id] : [])))]
    await Promise.all(parents.map(async (id) => own.set(id, (await recent(id)).online)))
    return dtos.map((d) => deviceFrom(d, d.parent_id ? own.get(d.parent_id) : undefined))
  }
  const toDevice = async (dto: Schemas['Device']) => (await toDevices([dto]))[0]!

  const latest = async (id: Id): Promise<PropertyReport[]> =>
    (await client.request('GET /devices/{device_id}/data', { path: { device_id: id } })).items.map(valueFrom)

  async function summary(id: Id): Promise<DeviceSummary> {
    const dto = await recent(id)
    // A product nobody has configured sends no list values: read them all.
    const values = dto.values.length || !dto.last_seen_at ? dto.values.map(valueFrom) : await latest(id)
    const result: DeviceSummary = {
      values: Object.fromEntries(values.map((v) => [v.property_id, v])),
      active_alarms: dto.active_alarms,
      alarm_level: dto.alarm_severity,
    }
    if (dto.child_count) {
      result.instruments_total = dto.child_count
      result.instruments_answering = dto.online ? (dto.children_online ?? 0) : 0
    }
    return result
  }

  async function total(query: Record<string, unknown>): Promise<number> {
    return (await client.request('GET /devices', { query: { ...query, limit: 1 } })).total
  }

  const categoriesParam = (categories?: string[]) => (categories?.length ? categories.join(',') : undefined)

  function deviceQuery(query: DeviceQuery) {
    return {
      q: query.search?.trim() || undefined,
      category: categoriesParam(query.categories),
      product_id: query.product_id,
      status: query.status,
      online: query.online,
      group_id: query.group_id,
      include_subgroups: query.group_id && query.include_subgroups ? true : undefined,
      ungrouped: query.ungrouped,
      alarm: query.alarm,
      bound: query.bound,
      answering: query.answering,
      parent_id: query.parent_id,
      behind_gateway: query.behind_gateway ?? (query.include_sub_devices === false && !query.parent_id ? false : undefined),
      sort: query.sort === 'name' || query.sort === 'last_seen' ? query.sort : undefined,
      order: query.sort === 'last_seen' ? ('desc' as const) : undefined,
    }
  }

  /** Every group, with the counts of its subtree. */
  async function groups(): Promise<DeviceGroup[]> {
    return (await client.all('GET /group-tree', {})).map(groupFrom)
  }

  async function alarms(active: boolean, max: number): Promise<Alarm[]> {
    return (await client.all('GET /alarms', { query: { active: active || undefined } }, max)).map(alarmFrom)
  }

  const products = async () => (await client.all('GET /products', {})).map(productFrom)
  const patchProduct = async (id: Id, body: Schemas['ProductUpdate']) =>
    productFrom(await client.request('PATCH /products/{product_id}', { path: { product_id: id }, body }))
  const patchDevice = async (id: Id, body: Schemas['DeviceUpdate']) =>
    remember(await client.request('PATCH /devices/{device_id}', { path: { device_id: id }, body }))

  return {
    features: {
      lineFigures: false, agents: false, collection: false, events: true,
      ownership: false, newKind: false, extendedFilters: false,
      deviceSorts: ['name', 'last_seen'], sampleScreens: true,
    },

    auth: {
      login: async (username, password) => ({ user: userFrom((await client.login(username, password)).account) }),
      logout: () => client.logout(),
      async restore() {
        if (!client.signedIn) return null
        return { user: userFrom((await client.refresh()).account) }
      },
      async setLocale(tag) {
        await client.request('PATCH /me', { body: { locale: tag } })
      },
      onExpired: (listener) => client.onExpired(listener),
    },

    tenants: {
      list: async (): Promise<Tenant[]> =>
        (await client.all('GET /tenants', {})).map(({ id, name, slug, status, timezone, default_locale }) => ({ id, name, slug, status, timezone, default_locale })),
      async context() {
        const found = await client.request('GET /context', {})
        const tenant = found.tenant
        const [catalog, all] = tenant
          ? await Promise.all([client.request('GET /catalog', {}), client.all('GET /products', {})])
          : [undefined, []]
        const kinds = new Map<string, CategoryInfo>()
        for (const p of all) {
          const kind = catalog?.categories.find((c) => c.key === p.category)
          const info = kinds.get(p.category) ?? {
            key: p.category,
            name: (kind && kindName(kind)) || p.category,
            icon: 'chip',
            tone: 'slate' as const,
            capabilities: [],
            provisioning: [],
          }
          info.capabilities = [...new Set([...info.capabilities, ...capabilitiesOf(p)])]
          info.provisioning = [...new Set<ProvisioningMode>([...info.provisioning, provisioningFrom(p.provisioning)])]
          kinds.set(p.category, info)
        }
        const categories = [...kinds.values()]
        return {
          tenant: {
            id: tenant?.id ?? '', name: tenant?.name ?? '', slug: tenant?.slug ?? '', status: tenant?.status ?? 'active',
            timezone: tenant?.timezone ?? '', default_locale: tenant?.default_locale ?? '',
          },
          brand: { name: tenant?.brands[0]?.name ?? tenant?.name ?? 'aiiot', logo_url: null, primary_color: '', secondary_color: '' },
          capabilities: [...new Set(categories.flatMap((c) => c.capabilities))],
          provisioning: [...new Set(categories.flatMap((c) => c.provisioning))],
          permissions: found.permissions,
          may_set_vendor_address: found.may_set_vendor_address,
          categories,
        }
      },
    },

    lines: {
      // Only what can be counted from the lists; no series, no breakdowns.
      async metrics(categories) {
        const category = categoriesParam(categories)
        const [all, online, mine, active] = await Promise.all([
          total({ category }),
          total({ category, online: true }),
          products(),
          alarms(true, TREE_MAX),
        ])
        const here = active.filter((a) => categories.includes(a.category))
        return {
          values: {
            total: all,
            online,
            products: mine.filter((p) => categories.includes(p.category)).length,
            alarms: here.length,
            alarms_critical: here.filter((a) => a.level === 'critical').length,
          },
          series: {},
          breakdowns: {},
        }
      },
    },

    alarms: {
      async list(categories, how) {
        const found = await alarms(!how?.all, how?.all ? 500 : TREE_MAX)
        return categories ? found.filter((a) => categories.includes(a.category)) : found
      },
      async acknowledge(id) {
        await client.request('POST /alarms/{alarm_id}/acknowledge', { path: { alarm_id: id } })
      },
      async rules(categories) {
        const [rules, mine] = await Promise.all([client.all('GET /alarm-rules', {}), products()])
        const ids = new Set(mine.filter((p) => categories.includes(p.category)).map((p) => p.id))
        return rules.filter((r) => ids.has(r.product_id)).map(ruleFrom)
      },
      async createRule(input) {
        const { device_id, clear_threshold, ...rest } = input
        const body = { ...rest, device_id: device_id ?? undefined, clear_threshold: clear_threshold ?? undefined }
        return ruleFrom(await client.request('POST /alarm-rules', { body }))
      },
      async updateRule(id, { comparison, threshold, clear_threshold, severity, enabled }) {
        const body = { comparison, threshold, clear_threshold: clear_threshold ?? threshold, severity, enabled }
        return ruleFrom(await client.request('PATCH /alarm-rules/{rule_id}', { path: { rule_id: id }, body }))
      },
      async removeRule(id) {
        await client.request('DELETE /alarm-rules/{rule_id}', { path: { rule_id: id } })
      },
    },

    catalog: {
      async get() {
        const found = await client.request('GET /catalog', {})
        return {
          protocols: found.protocols.map(({ key, name, ...traits }) => ({ id: key, name, traits })),
          capabilities: found.capabilities.map((c) => ({ id: c.key as Capability, name: c.name })),
          kinds: found.categories.map((c) => ({
            key: c.key,
            name: kindName(c),
            protocol: c.protocol,
            capabilities: c.capabilities as Capability[],
            provisioning: provisioningFrom(c.provisioning),
          })),
          suggested: Object.fromEntries(found.categories.map((c) => [c.key, thingModelFrom(c.thing_model)])),
        }
      },
    },

    devices: {
      async list(query) {
        const page = await client.request('GET /devices', {
          query: { ...deviceQuery(query), limit: Math.min(query.limit, 100), cursor: query.cursor },
        })
        return { items: await toDevices(page.items), next_cursor: page.next_cursor, total: page.total }
      },
      get: async (id) => toDevice(await device(id)),
      groups: () => groups(),
      async createGroup(name, parentId) {
        await client.request('POST /groups', { body: { name, parent_id: parentId ?? undefined } })
      },
      async renameGroup(id, name) {
        await client.request('PATCH /groups/{group_id}', { path: { group_id: id }, body: { name } })
      },
      async removeGroup(id) {
        await client.request('DELETE /groups/{group_id}', { path: { group_id: id } })
      },
      async update(id, patch) {
        const group_id = patch.group_id === undefined ? undefined : (patch.group_id ?? '')
        return toDevice(await patchDevice(id, { name: patch.name, group_id }))
      },
      async moveToGateway(id, parentId, address, confirm) {
        const body = { parent_id: parentId ?? '', address: parentId ? address : '', confirm }
        return toDevice(remember(await client.request('PUT /devices/{device_id}/parent', { path: { device_id: id }, body })))
      },
      summaries: async (ids) => Object.fromEntries(await Promise.all(ids.map(async (id) => [id, await summary(id)] as const))),
      async tree(query) {
        const [dtos, allGroups, active] = await Promise.all([
          client.all('GET /devices', { query: { category: categoriesParam(query.categories), sort: 'name' } }, TREE_MAX),
          groups(),
          alarms(true, TREE_MAX),
        ])
        return buildSites(
          { devices: await toDevices(dtos), groups: allGroups, alarms: active, text: (name) => name, noSite: i18n.global.t('groups.noSite') },
          query,
        )
      },
      reset: (id, confirm, key) => client.request('POST /devices/{device_id}/reset', { path: { device_id: id }, body: { confirm }, key }),
      async remove(id, confirm, key) {
        const removed = await client.request('POST /devices/{device_id}/delete', { path: { device_id: id }, body: { confirm }, key })
        fetched.delete(id)
        return removed
      },
      // A second request would make another code and void the first: sent once.
      createClaimCode: (id, expires) =>
        client.request('POST /devices/{device_id}/claim-code', { path: { device_id: id }, body: { expires_in_seconds: expires }, once: true }),
      createClaimCodes: async (ids, expires) =>
        (await client.request('POST /claim-codes', { body: { device_ids: ids, expires_in_seconds: expires }, once: true })).items,
      async revokeClaimCode(id) {
        await client.request('DELETE /devices/{device_id}/claim-code', { path: { device_id: id } })
      },
      async setStatus(ids, status) {
        for (const id of ids) await patchDevice(id, { status: status === 'disabled' ? 'disabled' : 'active' })
      },
      async move(ids, groupId) {
        if (!groupId) {
          for (const id of ids) await patchDevice(id, { group_id: '' })
          return
        }
        for (const part of chunks(ids, 100)) {
          await client.request('POST /groups/{group_id}/devices', { path: { group_id: groupId }, body: { device_ids: part } })
        }
      },
      async create(input) {
        const body: Schemas['NewDevice'] = {
          product_id: input.product_id,
          device_key: input.device_key || input.serial_number,
          serial_number: input.serial_number || undefined,
          name: input.name.trim() || undefined,
          group_id: input.group_id || undefined,
          parent_id: input.parent_id || undefined,
          address: input.parent_id ? input.address : undefined,
        }
        return toDevice(remember(await client.request('POST /devices', { body })))
      },
      import: (body, key) => client.request('POST /devices/import', { body, key }),
      properties: latest,
      async data(id) {
        const found = await client.request('GET /devices/{device_id}/data', { path: { device_id: id } })
        return { reports: found.items.map(valueFrom), failed: found.failed ?? {} }
      },
      async history(id, property, hours) {
        const to = new Date()
        const span = { property, from: new Date(to.getTime() - hours * 3_600_000).toISOString(), to: to.toISOString() }
        const path = { device_id: id }
        const raw = await client.request('GET /devices/{device_id}/history', { path, query: { ...span, limit: RAW_POINTS } })
        if (!raw.truncated) return samplesFrom(raw)
        const width = Math.ceil((hours * 3600) / CHART_BUCKETS)
        return samplesFromBuckets(await client.request('GET /devices/{device_id}/history/buckets', { path, query: { ...span, width } }))
      },
      async commands(id, cursor) {
        const page = await client.request('GET /devices/{device_id}/commands', { path: { device_id: id }, query: { limit: 20, cursor } })
        return { items: page.items.map(commandFrom), next_cursor: page.next_cursor }
      },
      // Commands are sent once. Nothing here or below repeats one.
      async setProperty(id, property, value) {
        const body = { values: { [property]: value } }
        return commandFrom(await client.request('POST /devices/{device_id}/properties', { path: { device_id: id }, body, once: true }))
      },
      async invoke(id, service, args) {
        const path = { device_id: id, service_id: service }
        return commandFrom(await client.request('POST /devices/{device_id}/services/{service_id}', { path, body: { arguments: args }, once: true }))
      },
      async cancelCommand(deviceId, commandId) {
        await client.request('DELETE /devices/{device_id}/commands/{command_id}', { path: { device_id: deviceId, command_id: commandId } })
      },
      watch: (id, on, signal) =>
        client.stream(
          `/devices/${encodeURIComponent(id)}/messages`,
          (type, data) => on({ type, ...(data as object) } as WatchEvent),
          signal,
        ),
      learningItems: unavailable,
      removeLearningItem: unavailable,
    },

    products: {
      list: products,
      get: async (id) => productFrom(await client.request('GET /products/{product_id}', { path: { product_id: id } })),
      async create(input) {
        const body: Schemas['NewProduct'] = {
          name: input.name,
          category: input.category,
          protocol: input.protocol || undefined,
          capabilities: input.capabilities,
          provisioning: provisioningTo(input.provisioning),
          thing_model: input.thing_model && thingModelTo(input.thing_model),
          presentation: Object.keys(input.presentation).length ? presentationTo(input.presentation, input.thing_model) : undefined,
        }
        return productFrom(await client.request('POST /products', { body }))
      },
      updateThingModel: (id, model, presentation) =>
        patchProduct(id, { thing_model: thingModelTo(model), presentation: presentation && presentationTo(presentation, model) }),
      updatePresentation: (id, presentation) => patchProduct(id, { presentation: presentationTo(presentation) }),
      update: (id, { require_proof, allow_plaintext_control, protocol_config }) =>
        patchProduct(id, { require_proof, allow_plaintext_control, protocol_config }),
      applyDefaults: async (id) =>
        (await client.request('POST /products/{product_id}/apply-category-defaults', { path: { product_id: id } })).added,
      display: (id) => client.request('GET /products/{product_id}/display', { path: { product_id: id } }),
      setDisplay: (id, body) => client.request('PUT /products/{product_id}/display', { path: { product_id: id }, body }),
    },

    categories: {
      list: () => client.all('GET /categories', {}),
      create: (body) => client.request('POST /categories', { body, idempotent: true }),
      update: (id, body) => client.request('PATCH /categories/{category_id}', { path: { category_id: id }, body }),
      async remove(id) {
        await client.request('DELETE /categories/{category_id}', { path: { category_id: id } })
      },
    },

    agents: {
      list: unavailable,
      voices: unavailable,
      llmProfiles: unavailable,
      create: unavailable,
      update: unavailable,
      remove: unavailable,
    },
    scada: lazyService(() => import('../fake/scadaSample').then((m) => m.createSampleScada())),
    admin: lazyService(() => import('./admin').then((m) => m.createHttpAdmin(client))),
    firmware: lazyService(() => import('./firmware').then((m) => m.createHttpFirmware(client))),
    wake: lazyService(() => import('./wake').then((m) => m.createHttpWake(client))),
  }
}
