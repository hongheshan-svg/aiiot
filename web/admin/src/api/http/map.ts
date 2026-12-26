// From what the API sends to what the console shows, and back.
import type { DeviceService, ThingService, PendingCommand, AlarmRule, Alarm, Device, DeviceGroup, HistorySample, Presentation, Product, PropertyReport, ProvisioningMode, Quality, ThingModel } from '../types'
import type { Schemas } from './contract'

export const provisioningFrom = (mode: string): ProvisioningMode => (mode === 'preregistered' ? 'pre_registered' : 'activation_code')
export const provisioningTo = (mode: ProvisioningMode): string => (mode === 'pre_registered' ? 'preregistered' : mode)

/** `good` or what the device said instead: anything unknown is doubtful. */
export const qualityFrom = (quality: string): Quality => (quality === 'good' || quality === 'bad' ? quality : 'uncertain')

export function valueFrom(v: Schemas['Value']): PropertyReport {
  const scalar = typeof v.value === 'number' || typeof v.value === 'string' || typeof v.value === 'boolean'
  return {
    property_id: v.property,
    value: scalar ? (v.value as number | string | boolean) : v.value === null ? null : JSON.stringify(v.value),
    quality: qualityFrom(v.quality),
    device_time: v.at,
    received_at: v.at,
    backfill: false,
  }
}

export function thingModelFrom(m: Schemas['ThingModel']): ThingModel {
  return {
    // Everything is carried along, members this console does not know included.
    ...m,
    properties: m.properties.map((p) => ({ ...p, name: p.name || p.id })),
    events: m.events.map((e) => ({ ...e, name: e.name || e.id })),
    services: m.services.map((s) => ({ ...s, name: s.name || s.id, source: s.source as 'mcp' | 'model' | undefined })),
  }
}

/** A name that only repeats the id was made up for showing, and is not stored. */
export function thingModelTo(m: ThingModel): Record<string, unknown> {
  const named = <T extends { id: string; name?: string }>(item: T) => ({ ...item, name: item.name === item.id ? undefined : item.name })
  return { ...m, properties: m.properties.map(named), events: m.events.map(named), services: m.services.map(named) }
}

/** The API keeps no rule for adding values up; the console derives one. */
export function presentationTo(p: Presentation, model?: ThingModel): Record<string, Schemas['PropertyHint']> {
  const ids = model && new Set(model.properties.map((x) => x.id))
  return Object.fromEntries(
    Object.entries(p)
      .filter(([id]) => !ids || ids.has(id))
      .map(([id, { key, list, widget }]) => [id, { key: !!key, list: !!list, widget }]),
  )
}

/**
 * The protocols whose devices take firmware. A gap of the contract: the catalog
 * does not say it, and no capability of the server stands for it, so the
 * console adds `ota`, which its menus and device tabs go by.
 */
const UPGRADABLE = ['xiaozhi', 'dtu']
export const capabilitiesOf = (p: Pick<Schemas['Product'], 'protocol' | 'capabilities'>): Product['capabilities'] => [
  ...(p.capabilities as Product['capabilities']),
  ...(UPGRADABLE.includes(p.protocol) && !p.capabilities.includes('ota') ? (['ota'] as const) : []),
]

export function productFrom(p: Schemas['Product']): Product {
  return {
    id: p.id,
    key: p.key,
    name: p.name,
    category: p.category,
    protocol: p.protocol,
    capabilities: capabilitiesOf(p),
    provisioning: provisioningFrom(p.provisioning),
    require_proof: p.require_proof,
    allow_plaintext_control: p.allow_plaintext_control,
    connection: p.connection,
    thing_model: thingModelFrom(p.thing_model),
    presentation: p.presentation as Presentation,
    protocol_config: { kind: 'raw', value: p.protocol_config },
    default_agent_id: null,
    board_types: p.board_types,
    status: p.status,
    check_in_url: '',
    device_count: p.device_count,
    created_at: p.created_at,
  }
}

/** `parentOnline` is what is known about the gateway of a device behind one. */
export function deviceFrom(d: Schemas['Device'], parentOnline?: boolean): Device {
  return {
    id: d.id,
    product_id: d.product_id,
    device_key: d.device_key,
    serial_number: d.serial_number,
    name: d.name || d.device_key,
    status: d.status,
    online: d.online,
    link_encrypted: d.online ? d.link_encrypted : null,
    // Offline behind an online gateway means: it does not answer on the bus.
    answering: d.parent_id && parentOnline && d.status === 'active' && d.last_seen_at ? d.online : null,
    last_seen_at: d.last_seen_at,
    firmware_version: d.firmware_version,
    board_type: d.board_type,
    ip: d.ip,
    activated_at: d.activated_at,
    agent_id: null,
    language: d.language,
    parent_id: d.parent_id,
    address: d.address,
    group_id: d.group_id,
    owner_label: '',
    child_count: d.child_count,
    children_online: d.children_online,
    bound: d.bound,
    ...('claim_code' in d ? { claim_code: d.claim_code as Schemas['ClaimCodeState'] | null } : {}),
    ...('services' in d && d.services ? { services: servicesFrom(d.services as Schemas['DeviceService'][]) } : {}),
    ...('tools_discovered_at' in d ? { tools_discovered_at: d.tools_discovered_at as string | null } : {}),
  }
}

const servicesFrom = (list: Schemas['DeviceService'][]): DeviceService[] =>
  list.map((s) => ({ ...s, name: s.name || s.id, source: s.source as ThingService['source'] }))

export function groupFrom(g: Schemas['GroupNode']): DeviceGroup {
  return { id: g.id, parent_id: g.parent_id, name: g.name, kind: g.kind, device_count: g.device_count, subtree_device_count: g.subtree_device_count }
}

export function alarmFrom(a: Schemas['Alarm']): Alarm {
  const unit = a.unit ? (a.unit === '%' ? '%' : ` ${a.unit}`) : ''
  return {
    id: a.id,
    device_id: a.device_id,
    device_name: a.device_name || a.device_key,
    category: a.category,
    title: `${a.property_name || a.property} · ${a.value}${unit}`,
    level: a.severity,
    active: a.active,
    started_at: a.first_at,
    acknowledged: !!a.acknowledged_at,
  }
}

export function ruleFrom(r: Schemas['AlarmRule']): AlarmRule {
  return {
    id: r.id, product_id: r.product_id, device_id: r.device_id, property: r.property, comparison: r.comparison,
    threshold: r.threshold, clear_threshold: r.clear_threshold, severity: r.severity, enabled: r.enabled,
  }
}

export function commandFrom(c: Schemas['Command']): PendingCommand {
  const service = c.kind === 'service'
  return {
    id: c.id,
    device_id: c.device_id,
    kind: service ? 'invoke_service' : 'set_property',
    service: c.service,
    // What a service was called with is not shown again: only the names.
    args: Object.entries(c.arguments).map(([name, v]) => ({ name, value: service ? null : typeof v === 'string' ? v : JSON.stringify(v) })),
    outcome: c.outcome,
    error_code: c.error_code,
    created_at: c.created_at,
    expires_at: c.expires_at,
    result: c.result,
  }
}

const numeric = (v: unknown): number | null => (typeof v === 'number' ? v : typeof v === 'boolean' ? Number(v) : null)

export function samplesFrom(history: Schemas['History']): HistorySample[] {
  return history.points.map((p) => ({ time: p.at, value: numeric(p.value), quality: qualityFrom(p.quality) }))
}

/** One sample per interval, the empty ones included, so that gaps stay gaps. */
export function samplesFromBuckets(body: Schemas['Buckets']): HistorySample[] {
  const width = body.width_seconds * 1000
  const byStart = new Map(body.buckets.map((b) => [Date.parse(b.start), b]))
  const first = body.buckets[0]
  if (!first) return []
  const out: HistorySample[] = []
  for (let at = Date.parse(first.start); at < Date.parse(body.to); at += width) {
    const b = byStart.get(at)
    const value = b?.avg ?? null
    out.push({ time: new Date(at).toISOString(), value, quality: value === null ? 'bad' : b!.bad ? 'uncertain' : 'good' })
  }
  return out
}
