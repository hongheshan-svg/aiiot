// Filling a screen's roles with a site's devices, and reading through them.
import type { LiveDevice, LiveFrame, LiveQuality, ReadBinding, RoleDef, ScreenDocument, ScreenNode, Site } from './types'

export interface Resolution {
  /** Role id to device id. */
  devices: Record<string, string>
  /** Roles no device of the site can fill. */
  missing: string[]
}

/**
 * Roles filled by hand win. The others take, in the order the roles are
 * declared, the site's unused devices of their product in address order, so
 * that identical sites need no configuration at all.
 */
export function resolveRoles(roles: readonly RoleDef[], site: Site, chosen: Record<string, string> = {}): Resolution {
  const devices: Record<string, string> = {}
  const used = new Set<string>()
  for (const role of roles) {
    const id = chosen[role.id]
    // A choice that no longer fits (device moved or of another product) is ignored.
    if (id && site.devices.some((d) => d.id === id && d.product === role.product)) {
      devices[role.id] = id
      used.add(id)
    }
  }
  const ordered = [...site.devices].sort((a, b) => a.address.localeCompare(b.address, 'en', { numeric: true }) || a.id.localeCompare(b.id))
  const missing: string[] = []
  for (const role of roles) {
    if (devices[role.id]) continue
    const found = ordered.find((d) => d.product === role.product && !used.has(d.id))
    if (!found) {
      missing.push(role.id)
      continue
    }
    devices[role.id] = found.id
    used.add(found.id)
  }
  return { devices, missing }
}

/** A value older than this is shown as stale, whatever its stored quality. */
export const STALE_AFTER_MS = 15_000

export interface Reading {
  value: number | string | boolean | null
  quality: LiveQuality
  time: number | null
}

export interface NodeState {
  inputs: Record<string, Reading>
  /** The worst of its bound values, or `unbound`. */
  quality: LiveQuality | 'unbound' | 'static'
  offline: boolean
  alarm: 'critical' | 'warning' | null
}

export function read(binding: ReadBinding, devices: Record<string, string>, frame: LiveFrame): Reading & { device: LiveDevice | undefined; deviceId: string | undefined } {
  const deviceId = devices[binding.role]
  const device = deviceId ? frame.devices[deviceId] : undefined
  const found = device?.values[binding.property]
  if (!found) return { value: null, quality: 'bad', time: null, device, deviceId }
  const stale = frame.time - found.time > STALE_AFTER_MS
  const quality: LiveQuality = found.quality === 'bad' ? 'bad' : stale ? 'stale' : found.quality
  return { value: quality === 'bad' ? null : found.value, quality, time: found.time, device, deviceId }
}

const rank: LiveQuality[] = ['good', 'uncertain', 'stale', 'bad']

export function nodeState(node: ScreenNode, devices: Record<string, string>, frame: LiveFrame): NodeState {
  const entries = Object.entries(node.inputs)
  const state: NodeState = { inputs: {}, quality: 'static', offline: false, alarm: null }
  const roles = new Set([...entries.map(([, b]) => b.role), ...Object.values(node.actions).map((b) => b.role)])
  for (const role of roles) {
    const id = devices[role]
    if (!id) {
      state.quality = 'unbound'
      continue
    }
    if (frame.devices[id]?.online === false) state.offline = true
    for (const a of frame.alarms) {
      if (a.deviceId === id && state.alarm !== 'critical') state.alarm = a.level
    }
  }
  for (const [input, binding] of entries) {
    const { value, quality, time } = read(binding, devices, frame)
    state.inputs[input] = { value, quality, time }
    if (state.quality === 'unbound') continue
    if (state.quality === 'static' || rank.indexOf(quality) > rank.indexOf(state.quality)) state.quality = quality
  }
  return state
}

/** Every property a document reads or writes, as `role.property`. */
export function readSet(doc: ScreenDocument): string[] {
  const found = new Set<string>()
  for (const n of doc.nodes) for (const b of [...Object.values(n.inputs), ...Object.values(n.actions)]) found.add(`${b.role}.${b.property}`)
  for (const l of doc.links) if (l.flow) found.add(`${l.flow.role}.${l.flow.property}`)
  return [...found].sort()
}
