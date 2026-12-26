// How firmware records are shown and what a refused request says.
import type { Campaign, CampaignStatus, FirmwareStatus, UpgradeState } from '@/api/firmware'
import { ApiError } from '@/api/services'
import { i18n } from '@/i18n'
import { errorText } from './errors'

type Tone = 'success' | 'warning' | 'danger' | 'info' | 'primary'

export const firmwareTone: Record<FirmwareStatus, Tone> = { draft: 'warning', released: 'success', withdrawn: 'info' }
export const campaignTone: Record<CampaignStatus, Tone> = { draft: 'info', running: 'primary', paused: 'warning', done: 'success' }
export const upgradeTone: Record<UpgradeState, Tone> = {
  pending: 'info', offered: 'primary', downloading: 'primary', succeeded: 'success', unverified: 'warning', failed: 'danger', cancelled: 'info',
}

/** A campaign without a name of its own goes by its version. */
export const campaignName = (c: Campaign): string => c.name || c.firmware.version

/** A code the catalog does not know is shown as it is. */
export function upgradeError(code: string): string {
  const key = `fw.upgrade.error.${code}`
  return code && i18n.global.te(key) ? i18n.global.t(key) : code
}

const PLAIN: Record<string, string> = {
  'firmware.too_large': 'tooLarge',
  'firmware.already_exists': 'exists',
  'firmware.unsupported': 'unsupported',
}

/** The refusal in plain words, with the server's technical remark after it. */
export function firmwareError(error: unknown): string {
  if (!(error instanceof ApiError)) return errorText(error)
  const plain = PLAIN[error.code]
  if (plain) return i18n.global.t(`fw.errors.${plain}`)
  const lines = error.fields.map((f) => {
    const key = `fw.errors.${f.field}`
    const words = i18n.global.te(key) ? i18n.global.t(key) : f.field
    return f.detail ? `${words} — ${f.detail.replace(/^firmware: \w+: /, '')}` : words
  })
  return lines.length ? lines.join('\n') : errorText(error)
}

/** Devices chosen elsewhere for the next campaign; ids stay out of the address. */
let chosen: { productId: string; deviceIds: string[] } | null = null
export const chooseForCampaign = (value: typeof chosen) => (chosen = value)
export function takeChosen(): typeof chosen {
  const value = chosen
  chosen = null
  return value
}
