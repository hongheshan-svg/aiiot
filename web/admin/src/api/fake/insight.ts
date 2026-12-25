// Invented figures: what a real server would add up from its records.
import { ApiError } from '../services'
import type { Device, DeviceSummary, Id, LineMetrics, Product, PropertyReport, Series, SiteNode, SiteReason, Slice, TreeQuery } from '../types'
import { ago, random, type TenantData } from './seed'
import { localize, tx } from './text'

export function hash(text: string): number {
  let h = 2166136261
  for (let i = 0; i < text.length; i++) h = Math.imul(h ^ text.charCodeAt(i), 16777619)
  return h >>> 0
}

export function productOf(data: TenantData, device: Device): Product {
  const found = data.products.find((p) => p.id === device.product_id)
  if (!found) throw new ApiError(404, 'resource.not_found')
  return found
}

export function reportsOf(data: TenantData, device: Device): PropertyReport[] {
  const reports = data.reports.get(device.id) ?? []
  // Seeded faults, so that bad and doubtful values can be seen.
  return reports.map((r) => {
    if (device.id.endsWith('gw-1-m2') && r.property_id === 'current_a') return { ...r, value: null, quality: 'bad' as const }
    if (device.id.endsWith('gw-1-m2') && r.property_id === 'active_power') return { ...r, quality: 'uncertain' as const, backfill: true }
    return device.answering === false ? { ...r, quality: 'bad' as const } : r
  })
}

const characterHue: Record<string, number> = { 'ag-bear': 28, 'ag-teacher': 140, 'ag-en': 258 }

export function summarise(data: TenantData, device: Device): DeviceSummary {
  const product = productOf(data, device)
  const rand = random(hash(device.id))
  rand()
  const values = Object.fromEntries(reportsOf(data, device).map((r) => [r.property_id, r]))
  // A spread of batteries, a few of them low.
  const battery = values.battery
  if (battery && typeof battery.value === 'number' && !/-(1|3)$/.test(device.id)) values.battery = { ...battery, value: 8 + Math.floor(rand() * 90) }
  const alarms = data.alarms.filter((a) => a.device_id === device.id)
  const summary: DeviceSummary = {
    values,
    active_alarms: alarms.length,
    alarm_level: alarms.some((a) => a.level === 'critical') ? 'critical' : alarms.length ? 'warning' : null,
  }
  const used = device.status !== 'inactive'
  if (product.capabilities.includes('voice')) {
    const agent = data.agents.find((a) => a.id === (device.agent_id ?? product.default_agent_id))
    summary.character = agent ? { id: agent.id, name: agent.name, hue: characterHue[agent.id] ?? hash(agent.id) % 360 } : null
    summary.talking = device.online && (device.id === 'toy-1' || rand() < 0.006)
    summary.conversations_today = !used ? 0 : device.online ? 1 + Math.floor(rand() * 14) : Math.floor(rand() * 5)
    summary.last_conversation_at = used ? (summary.talking ? ago(0.5) : device.online ? ago(4 + rand() * 90) : ago(120 + rand() * 4000)) : null
  }
  if (product.capabilities.includes('gateway')) {
    const children = data.devices.filter((d) => d.parent_id === device.id)
    summary.instruments_total = children.length
    summary.instruments_answering = device.online ? children.filter((d) => d.answering !== false).length : 0
  }
  if (product.capabilities.includes('learning')) {
    const items = data.learning.get(device.id) ?? data.learning.get('learn-1') ?? []
    const offset = hash(device.id) % Math.max(items.length, 1)
    summary.learning_minutes_today = !used ? 0 : device.online ? 6 + Math.floor(rand() * 48) : Math.floor(rand() * 12)
    summary.items_total = data.learning.get(device.id)?.length ?? 3 + Math.floor(rand() * 60)
    summary.recognised_today = summary.learning_minutes_today ? 1 + Math.floor(summary.learning_minutes_today / 6) : 0
    summary.mode = device.id === 'learn-1' || rand() < 0.6 ? 'bilingual' : rand() < 0.5 ? 'single' : 'reading'
    summary.recent_items = used ? [...items.slice(offset), ...items.slice(0, offset)].slice(0, 6) : []
    if (device.id === 'learn-1') summary.recent_items = items.slice(0, 6)
  }
  return summary
}

export function siteTree(data: TenantData, query: TreeQuery, locale: string): SiteNode[] {
  const lineOf = new Map(data.products.map((p) => [p.id, p.category]))
  const mine = data.devices.filter((d) => query.categories.includes(lineOf.get(d.product_id)!))
  const needle = query.search?.trim().toLowerCase()
  const alarmed = (d: Device, level: TreeQuery['alarm']) => {
    const found = data.alarms.filter((a) => a.device_id === d.id)
    if (level === 'none') return !found.length
    return found.some((a) => level === 'any' || a.level === 'critical')
  }
  const matches = (d: Device) =>
    (!needle || [localize(d.name, locale), d.serial_number, d.device_key].some((v) => v.toLowerCase().includes(needle))) &&
    (!query.alarm || alarmed(d, query.alarm)) &&
    (!query.silent || d.answering === false || (!d.parent_id && !d.online))
  const filtering = !!(needle || query.alarm || query.silent)

  // A site is a group that holds devices; its name carries the path above it.
  const nameOf = (id: string) => {
    const names: string[] = []
    for (let g = data.groups.find((x) => x.id === id); g; g = data.groups.find((x) => x.id === g!.parent_id)) names.unshift(localize(g.name, locale))
    return names.join(' · ')
  }
  const wanted = query.group_id ? new Set([query.group_id]) : null
  if (wanted) for (const g of data.groups) if (g.parent_id && wanted.has(g.parent_id)) wanted.add(g.id)

  const gateways = mine.filter((d) => !d.parent_id)
  const siteIds = [...data.groups.map((g) => g.id), '']
  return siteIds.flatMap((siteId) => {
    if (wanted && !wanted.has(siteId)) return []
    const here = gateways.filter((d) => (d.group_id ?? '') === siteId)
    if (!here.length) return []
    const reasons: SiteReason[] = []
    let critical = false
    const rows = here.map((device) => {
      const instruments = mine.filter((d) => d.parent_id === device.id)
      for (const d of [device, ...instruments]) {
        if (d === device && !d.online && d.status === 'active') {
          critical = true
          reasons.push({ code: 'gateway_offline', device_name: d.name })
        } else if (d.answering === false) reasons.push({ code: 'instrument_silent', device_name: d.name })
        for (const a of data.alarms.filter((x) => x.device_id === d.id)) {
          if (a.title && d.online) reasons.push({ code: 'alarm', device_name: d.name })
          if (a.level === 'critical') critical = true
        }
      }
      const shown = filtering && !matches(device) ? instruments.filter(matches) : instruments
      return { device, instruments: shown, keep: !filtering || matches(device) || shown.length > 0 }
    })
    const state: SiteNode['state'] = critical ? 'critical' : reasons.length ? 'warning' : 'ok'
    const kept = rows.filter((r) => r.keep).map(({ device, instruments }) => ({ device, instruments }))
    if (!kept.length) return []
    return [{ id: siteId || 'none', name: siteId ? nameOf(siteId) : tx('未分组', 'No site'), state, reasons, gateways: kept }]
  })
}

const hours = Array.from({ length: 24 }, (_, i) => `${String(i).padStart(2, '0')}:00`)

function days(count: number): string[] {
  return Array.from({ length: count }, (_, i) => ago(60 * 24 * (count - 1 - i)).slice(0, 10))
}

function series(labels: string[], seed: string, level: number, spread: number, shape: (i: number) => number = () => 1): Series {
  const rand = random(hash(seed))
  return { labels, values: labels.map((_, i) => Math.round(level * shape(i) * (1 - spread / 2 + rand() * spread))) }
}

const count = <T>(items: T[], key: (item: T) => string | null): Map<string, number> => {
  const found = new Map<string, number>()
  for (const item of items) {
    const k = key(item)
    if (k) found.set(k, (found.get(k) ?? 0) + 1)
  }
  return found
}
const slices = (found: Map<string, number>): Slice[] => [...found].map(([id, value]) => ({ id, label: id, value })).sort((a, b) => b.value - a.value)

/** Every figure any console reads; a line gets those its capabilities give. */
export function metrics(data: TenantData, categories: string[], empty: boolean, locale: string): LineMetrics {
  const products = data.products.filter((p) => categories.includes(p.category))
  const ids = new Set(products.map((p) => p.id))
  const devices = empty ? [] : data.devices.filter((d) => ids.has(d.product_id))
  const out: LineMetrics = { values: { products: products.length, total: devices.length }, series: {}, breakdowns: {} }
  if (!devices.length) return out
  const seed = categories.join()
  const v = out.values
  const online = devices.filter((d) => d.online)
  const capabilities = new Set(products.flatMap((p) => p.capabilities))
  const summaries = devices.map((d) => summarise(data, d))
  v.online = online.length
  v.active_today = devices.filter((d) => d.last_seen_at && Date.now() - Date.parse(d.last_seen_at) < 86_400_000).length
  v.new_7d = Math.max(1, Math.round(devices.length * 0.035))
  v.alarms = data.alarms.filter((a) => categories.includes(a.category)).length
  v.alarms_critical = data.alarms.filter((a) => categories.includes(a.category) && a.level === 'critical').length
  v.alarms_warning = v.alarms - v.alarms_critical
  out.series.online = series(hours, `${seed}online`, online.length, 0.12, (i) => 0.55 + 0.45 * Math.max(0, Math.sin(((i - 6) / 24) * Math.PI * 1.6)))
  out.breakdowns.firmware = slices(count(devices, (d) => d.firmware_version))

  if (capabilities.has('voice')) {
    v.conversations_today = summaries.reduce((sum, s) => sum + (s.conversations_today ?? 0), 0)
    out.series.conversations = series(days(14), `${seed}conv`, v.conversations_today, 0.35, (i) => 0.8 + i * 0.015)
    out.series.conversations.values[13] = v.conversations_today
    const evening = [1, 0, 0, 0, 0, 1, 6, 14, 9, 5, 4, 7, 9, 5, 4, 6, 9, 13, 18, 24, 27, 16, 6, 2]
    out.series.conversations_by_hour = series(hours, `${seed}hour`, v.conversations_today / 190, 0.2, (i) => evening[i]!)
    v.latency_p50_ms = 820
    v.latency_p95_ms = 1760
    out.series.latency_p50 = series(days(14), `${seed}p50`, 840, 0.12)
    out.series.latency_p95 = series(days(14), `${seed}p95`, 1750, 0.18)
    v.asr_minutes = Math.round(v.conversations_today * 0.9)
    v.tts_characters = v.conversations_today * 310
    v.llm_tokens = v.conversations_today * 2400
    v.blocked = Math.round(v.conversations_today * 0.004) + 2
    const used = count(summaries, (s) => s.character?.id ?? null)
    out.breakdowns.characters = data.agents
      .map((a) => ({ id: a.id, label: a.name, value: (used.get(a.id) ?? 0) * 4 + (a.id === 'ag-en' ? Math.round(devices.length / 9) : 0), hue: characterHue[a.id] ?? hash(a.id) % 360 }))
      .filter((a) => a.value)
      .sort((a, b) => b.value - a.value)
  }
  if (capabilities.has('gateway')) {
    const gateways = devices.filter((d) => !d.parent_id && productOf(data, d).capabilities.includes('gateway'))
    const instruments = devices.filter((d) => d.parent_id)
    v.gateways = gateways.length
    v.gateways_online = gateways.filter((d) => d.online).length
    v.instruments = instruments.length
    v.instruments_answering = instruments.filter((d) => d.online).length
    const minute = Array.from({ length: 30 }, (_, i) => ago(29 - i))
    out.series.samples = series(minute, `${seed}samples`, instruments.length * 11, 0.1, (i) => (i > 18 && i < 22 ? 0.6 : 1))
    v.samples_per_minute = out.series.samples.values[29]!
    const bands: [string, number, number][] = [['excellent', -80, 0], ['good', -90, -80], ['fair', -100, -90], ['poor', -200, -100]]
    const levels = gateways.map((d) => -72 - (hash(d.id) % 34))
    out.breakdowns.signal = bands.map(([id, low, high]) => ({ id, label: id, value: levels.filter((x) => x > low && x <= high).length }))
    v.cellular_mb = Math.round(gateways.length * 318.5)
    v.cellular_quota_mb = gateways.length * 1024
    out.series.cellular = series(days(14), `${seed}cell`, gateways.length * 11, 0.4)
  }
  if (capabilities.has('learning')) {
    v.learning_minutes = summaries.reduce((sum, s) => sum + (s.learning_minutes_today ?? 0), 0)
    v.recognised_today = summaries.reduce((sum, s) => sum + (s.recognised_today ?? 0), 0)
    v.new_items = Math.round(v.recognised_today * 0.72)
    v.bilingual = summaries.filter((s) => s.mode === 'bilingual').length
    out.series.learning_minutes = series(days(14), `${seed}learn`, v.learning_minutes, 0.3, (i) => (i % 7 > 4 ? 1.3 : 0.9))
    out.series.learning_minutes.values[13] = v.learning_minutes
    const items = data.learning.get('learn-1') ?? []
    const weights = [0.31, 0.24, 0.17, 0.13, 0.09, 0.06]
    const names = [...new Set(items.map((i) => localize(i.category, locale)))]
    out.breakdowns.categories = names.map((label, i) => ({ id: label, label, value: Math.round(v.recognised_today! * (weights[i] ?? 0.03)), hue: items.find((x) => localize(x.category, locale) === label)!.hue }))
  }
  // What every model gives: totals and averages of its numeric properties.
  for (const p of products.flatMap((x) => x.thing_model.properties)) {
    const found = summaries.flatMap((s) => (typeof s.values[p.id]?.value === 'number' && s.values[p.id]!.quality !== 'bad' ? [s.values[p.id]!.value as number] : []))
    const total = found.reduce((a, b) => a + b, 0)
    v[`sum.${p.id}`] = Math.round(total * 10) / 10
    v[`avg.${p.id}`] = found.length ? Math.round((total / found.length) * 10) / 10 : 0
    if (p.type === 'int' || p.type === 'float') {
      const rand = random(hash(seed + p.id))
      out.series[`property.${p.id}`] = { labels: hours, values: hours.map(() => Math.round(v[`avg.${p.id}`]! * (0.92 + rand() * 0.16) * 100) / 100) }
    } else if (p.type === 'bool') {
      v[`on.${p.id}`] = summaries.filter((s) => s.values[p.id]?.value === true).length
    }
  }
  return out
}

export const summaryMap = (data: TenantData, ids: Id[]): Record<Id, DeviceSummary> =>
  Object.fromEntries(ids.flatMap((id) => {
    const device = data.devices.find((d) => d.id === id)
    return device ? [[id, summarise(data, device)]] : []
  }))
