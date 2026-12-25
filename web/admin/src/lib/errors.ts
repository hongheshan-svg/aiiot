import { ApiError } from '@/api/services'
import { i18n } from '@/i18n'

/** The console's own copy for an error code; the server's detail is not parsed. */
export function errorText(error: unknown): string {
  const code = error instanceof ApiError ? error.code : 'unknown'
  const key = `errors.${code}`
  return i18n.global.te(key) ? i18n.global.t(key) : i18n.global.t('errors.unknown')
}
