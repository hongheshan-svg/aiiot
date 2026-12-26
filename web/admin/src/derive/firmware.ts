// What the console can tell from the firmware records about one device: what is
// newer, what is running, and why nothing reaches it.
import type { DeviceFirmware, Firmware, Upgrade, UpgradeState, VersionCount } from '@/api/firmware'
import type { Device, Product } from '@/api/types'

/** Attempts per version after which the server stops by itself. */
export const MAX_ATTEMPTS = 3

const DOTTED = /^\d+(\.\d+)*$/

/** Dotted integers, as the server compares them; null when either is not. */
export function compareVersions(a: string, b: string): number | null {
  if (!DOTTED.test(a) || !DOTTED.test(b)) return null
  const x = a.split('.').map(Number)
  const y = b.split('.').map(Number)
  for (let i = 0; i < Math.max(x.length, y.length); i++) {
    const d = (x[i] ?? 0) - (y[i] ?? 0)
    if (d) return Math.sign(d)
  }
  return 0
}

/** Released images that are newer for this component of this device, newest first. */
export function newerReleases(library: Firmware[], productId: string, component: string, board: string, current: string): Firmware[] {
  return library
    .filter((f) => f.status === 'released' && f.product_id === productId && f.component === component)
    .filter((f) => !f.board_type || f.board_type === board)
    .filter((f) => (compareVersions(f.version, current) ?? 0) > 0)
    .filter((f) => !f.min_version || (compareVersions(current, f.min_version) ?? -1) >= 0)
    .sort((a, b) => compareVersions(b.version, a.version) ?? 0)
}

/** How many devices run exactly the version of this image, from the counts. */
export function devicesRunning(rows: VersionCount[], f: Firmware): number {
  return rows
    .filter((r) => r.product_id === f.product_id && r.component === f.component && (!f.board_type || r.board_type === f.board_type))
    .filter((r) => compareVersions(r.version, f.version) === 0)
    .reduce((n, r) => n + r.devices, 0)
}

const RUNNING: UpgradeState[] = ['pending', 'offered', 'downloading']
export const isRunning = (u: Upgrade): boolean => RUNNING.includes(u.status)

export type Blocked = Exclude<DeviceFirmware['blocked'], ''>

/** The demo's stand-in for what the server answers as `blocked`. */
export function blockedBy(device: Device, product: Product, upgrades: Upgrade[]): Blocked | null {
  if (device.status === 'disabled') return 'disabled'
  if (device.parent_id) return 'behind_gateway'
  const running = upgrades.find(isRunning)
  if (running?.error === 'insecure_link' || (device.link_encrypted === false && !product.allow_plaintext_control)) return 'insecure_link'
  if (running?.error === 'unusable_address') return 'unusable_address'
  const last = upgrades[0]
  if (last?.status === 'failed' && last.attempts >= MAX_ATTEMPTS) return 'given_up'
  return compareVersions(device.firmware_version, '0') === null ? 'no_version' : null
}
