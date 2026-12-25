// Sites, gateways and instruments as one tree, from flat records. The fake
// backend and the HTTP backend both build it here.
import type { Alarm, Device, DeviceGroup, SiteNode, SiteReason, TreeQuery } from '@/api/types'

export interface SiteSources {
  /** The devices of the line. */
  devices: Device[]
  groups: DeviceGroup[]
  alarms: Alarm[]
  /** In the language of the console. */
  text: (name: string) => string
  /** The site of gateways that are in no group. */
  noSite: string
}

export function buildSites({ devices, groups, alarms, text, noSite }: SiteSources, query: TreeQuery): SiteNode[] {
  const needle = query.search?.trim().toLowerCase()
  const alarmed = (d: Device, level: TreeQuery['alarm']) => {
    const found = alarms.filter((a) => a.device_id === d.id)
    if (level === 'none') return !found.length
    return found.some((a) => level === 'any' || a.level === 'critical')
  }
  const matches = (d: Device) =>
    (!needle || [text(d.name), d.serial_number, d.device_key].some((v) => v.toLowerCase().includes(needle))) &&
    (!query.alarm || alarmed(d, query.alarm)) &&
    (!query.silent || d.answering === false || (!d.parent_id && !d.online))
  const filtering = !!(needle || query.alarm || query.silent)

  // A site is a group that holds devices; its name carries the path above it.
  const nameOf = (id: string) => {
    const names: string[] = []
    for (let g = groups.find((x) => x.id === id); g; g = groups.find((x) => x.id === g!.parent_id)) names.unshift(text(g.name))
    return names.join(' · ')
  }
  const wanted = query.group_id ? new Set([query.group_id]) : null
  if (wanted) for (let size = 0; size !== wanted.size; ) {
    size = wanted.size
    for (const g of groups) if (g.parent_id && wanted.has(g.parent_id)) wanted.add(g.id)
  }

  const gateways = devices.filter((d) => !d.parent_id)
  return [...groups.map((g) => g.id), ''].flatMap((siteId) => {
    if (wanted && !wanted.has(siteId)) return []
    const here = gateways.filter((d) => (d.group_id ?? '') === siteId)
    if (!here.length) return []
    const reasons: SiteReason[] = []
    let critical = false
    const rows = here.map((device) => {
      const instruments = devices.filter((d) => d.parent_id === device.id)
      for (const d of [device, ...instruments]) {
        if (d === device && !d.online && d.status === 'active') {
          critical = true
          reasons.push({ code: 'gateway_offline', device_name: d.name })
        } else if (d.answering === false) reasons.push({ code: 'instrument_silent', device_name: d.name })
        for (const a of alarms.filter((x) => x.device_id === d.id)) {
          if (a.title && d.online) reasons.push({ code: 'alarm', device_name: d.name })
          if (a.level === 'critical') critical = true
        }
      }
      const shown = filtering && !matches(device) ? instruments.filter(matches) : instruments
      return { device, instruments: shown, keep: !filtering || matches(device) || shown.length > 0 }
    })
    const offline = here.filter((d) => !d.online).length
    const wrong = critical ? 'critical' : reasons.length ? 'warning' : undefined
    const state: SiteNode['state'] = here.every((d) => !d.online && !d.last_seen_at)
      ? (wrong ?? 'never')
      : offline
        ? 'offline'
        : (wrong ?? 'ok')
    const kept = rows.filter((r) => r.keep).map(({ device, instruments }) => ({ device, instruments }))
    if (!kept.length) return []
    return [{ id: siteId || 'none', name: siteId ? nameOf(siteId) : noSite, state, reasons, total: here.length, offline, gateways: kept }]
  })
}
