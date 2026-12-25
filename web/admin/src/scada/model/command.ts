// A control is a thing of its own with a state machine; nothing in it resends.
import type { ThingProperty } from '@/api/types'
import type { LiveQuality, Permission } from './types'

export type Refusal =
  | 'shared'
  | 'permission'
  | 'read_only'
  | 'range'
  | 'unencrypted'
  | 'offline'
  | 'stale_value'

export interface ControlRequest {
  /** Opened through a share link: can never control. */
  shared: boolean
  permission: Permission
  property: ThingProperty | undefined
  value: number | boolean
  online: boolean
  offlinePolicy: 'refuse' | 'queue'
  encrypted: boolean
  allowUnencrypted: boolean
  /** Quality of the value being replaced. */
  currentQuality: LiveQuality
}

export type Verdict = { ok: true; queue: boolean } | { ok: false; reason: Refusal }

/** The checks the platform makes; the order decides which reason is shown. */
export function checkControl(r: ControlRequest): Verdict {
  const no = (reason: Refusal): Verdict => ({ ok: false, reason })
  if (r.shared) return no('shared')
  if (r.permission !== 'operate') return no('permission')
  if (!r.property || r.property.access !== 'rw') return no('read_only')
  if (r.property.type === 'bool') {
    if (typeof r.value !== 'boolean') return no('range')
  } else {
    if (typeof r.value !== 'number' || !Number.isFinite(r.value)) return no('range')
    if (r.property.type === 'int' && !Number.isInteger(r.value)) return no('range')
    if (r.property.min !== undefined && r.value < r.property.min) return no('range')
    if (r.property.max !== undefined && r.value > r.property.max) return no('range')
  }
  if (!r.encrypted && !r.allowUnencrypted) return no('unencrypted')
  if (!r.online) return r.offlinePolicy === 'queue' ? { ok: true, queue: true } : no('offline')
  if (r.currentQuality === 'stale' || r.currentQuality === 'bad') return no('stale_value')
  return { ok: true, queue: false }
}

export type Phase =
  | 'selected'
  | 'confirmed'
  | 'queued'
  | 'sent'
  | 'acknowledged'
  | 'succeeded'
  | 'mismatch'
  | 'rejected'
  | 'unknown'
  | 'refused'
  | 'cancelled'
  | 'expired'

export type CommandEvent =
  | { type: 'confirm' }
  | { type: 'refuse'; reason: Refusal }
  | { type: 'queue' }
  | { type: 'send' }
  | { type: 'ack' }
  | { type: 'reject' }
  | { type: 'readback'; value: number | boolean }
  | { type: 'timeout' }
  | { type: 'cancel' }
  | { type: 'expire' }

export interface Command {
  id: string
  deviceId: string
  deviceName: string
  siteName: string
  property: string
  propertyName: string
  unit: string
  value: number | boolean
  previous: number | string | boolean | null
  readback: number | boolean | null
  phase: Phase
  reason: Refusal | null
  /** Where the control came from, for the audit log. */
  actor: string
  log: { phase: Phase; at: number }[]
}

const allowed: Record<Phase, CommandEvent['type'][]> = {
  selected: ['confirm', 'refuse', 'cancel'],
  confirmed: ['refuse', 'queue', 'send'],
  queued: ['send', 'cancel', 'expire', 'refuse'],
  sent: ['ack', 'reject', 'timeout'],
  acknowledged: ['readback', 'timeout'],
  succeeded: [],
  mismatch: [],
  rejected: [],
  unknown: [],
  refused: [],
  cancelled: [],
  expired: [],
}

export const isFinal = (phase: Phase): boolean => allowed[phase].length === 0

export function matches(wanted: number | boolean, got: number | boolean): boolean {
  if (typeof wanted === 'number' && typeof got === 'number') return Math.abs(wanted - got) <= 1e-6 * Math.max(1, Math.abs(wanted))
  return wanted === got
}

/** Returns the same command when the event does not apply to its phase. */
export function advance(command: Command, event: CommandEvent, at: number): Command {
  if (!allowed[command.phase].includes(event.type)) return command
  const next: Record<CommandEvent['type'], Phase> = {
    confirm: 'confirmed',
    refuse: 'refused',
    queue: 'queued',
    send: 'sent',
    ack: 'acknowledged',
    reject: 'rejected',
    readback: 'succeeded',
    timeout: 'unknown',
    cancel: 'cancelled',
    expire: 'expired',
  }
  let phase = next[event.type]
  if (event.type === 'readback' && !matches(command.value, event.value)) phase = 'mismatch'
  return {
    ...command,
    phase,
    reason: event.type === 'refuse' ? event.reason : command.reason,
    readback: event.type === 'readback' ? event.value : command.readback,
    log: [...command.log, { phase, at }],
  }
}
