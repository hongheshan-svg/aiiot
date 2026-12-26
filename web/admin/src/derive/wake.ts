// What the wake counts say, and how little a small count says.
import type { WakeCounts, WakeStatRow } from '@/api/wake'

/** Below this many wake-ups a share is noise more than a finding. */
export const SMALL = 30

export const COUNTS = [
  'wakes', 'followed_by_speech', 'followed_by_nothing', 'second_check_accepted', 'second_check_rejected', 'second_check_failed',
] as const satisfies readonly (keyof WakeCounts)[]

/** Of the wake-ups whose outcome is known, how many nobody followed. */
export function silentShare(c: WakeCounts): { share: number; of: number } | null {
  const of = c.followed_by_speech + c.followed_by_nothing
  return of ? { share: c.followed_by_nothing / of, of } : null
}

export type Dimension = 'day' | 'model_version' | 'firmware_version' | 'sensitivity'
export type Group = WakeCounts & { key: string }

export function groupBy(rows: WakeStatRow[], by: Dimension): Group[] {
  const groups = new Map<string, Group>()
  for (const row of rows) {
    let group = groups.get(row[by])
    if (!group) {
      groups.set(row[by], (group = { key: row[by], wakes: 0, followed_by_speech: 0, followed_by_nothing: 0, second_check_accepted: 0, second_check_rejected: 0, second_check_failed: 0 }))
    }
    for (const name of COUNTS) group[name] += row[name]
  }
  // Days newest first, the rest by name.
  return [...groups.values()].sort((a, b) => (by === 'day' ? b.key.localeCompare(a.key) : a.key.localeCompare(b.key, undefined, { numeric: true })))
}
