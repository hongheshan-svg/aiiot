// Sending something to a device and saying how it went. Nothing here sends
// twice: an outcome nobody knows stays unknown until a person decides.
import { ElMessage } from 'element-plus'
import type { CommandOutcome, PendingCommand } from '@/api/types'
import { ApiError } from '@/api/services'
import { i18n } from '@/i18n'
import { errorText } from './errors'

export const outcomeTone: Record<CommandOutcome, 'success' | 'warning' | 'danger' | 'info'> = {
  applied: 'success', mismatch: 'warning', queued: 'info', refused: 'danger', unknown: 'warning', expired: 'info', cancelled: 'info',
}

/** The code of a command is an open set: the device may answer with its own. */
export function commandErrorText(code: string): string {
  const key = `control.commandError.${code}`
  return i18n.global.te(key) ? i18n.global.t(key) : i18n.global.t('control.commandError.other', { code })
}

export interface Sent {
  command?: PendingCommand
  error?: ApiError
}

export async function sendCommand(run: () => Promise<PendingCommand>): Promise<Sent> {
  const t = i18n.global.t
  try {
    const command = await run()
    const said = t(`control.toast.${command.outcome}`)
    const reason = command.error_code && command.outcome !== 'applied' ? commandErrorText(command.error_code) : ''
    const tone = outcomeTone[command.outcome]
    ElMessage({ type: tone === 'danger' ? 'error' : tone, message: reason ? `${said}${t('common.colon')}${reason}` : said, duration: 6000 })
    return { command }
  } catch (e) {
    const error = e instanceof ApiError ? e : new ApiError(0, 'unknown')
    // Without an answer from the platform, the command may be on its way.
    const lost = error.status === 0 || error.status >= 500
    ElMessage({ type: lost ? 'warning' : 'error', message: lost ? t('control.maybeSent') : errorText(error), duration: 8000 })
    return { error }
  }
}
