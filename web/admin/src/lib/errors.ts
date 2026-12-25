import { ApiError, type FieldProblem } from '@/api/services'
import { i18n } from '@/i18n'

/** The console's own copy for an error code; the server's detail is not parsed. */
export function errorText(error: unknown): string {
  const code = error instanceof ApiError ? error.code : 'unknown'
  const key = `errors.${code}`
  return i18n.global.te(key) ? i18n.global.t(key) : i18n.global.t('errors.unknown')
}

export function fieldText(problem: FieldProblem): string {
  const key = `errors.field.${problem.code}`
  return i18n.global.te(key) ? i18n.global.t(key) : i18n.global.t('errors.field.unknown')
}

/** What was wrong with each field of a refused request, by dotted path. */
export function fieldErrors(error: unknown): Record<string, string> {
  if (!(error instanceof ApiError)) return {}
  return Object.fromEntries(error.fields.map((f) => [f.field, fieldText(f)]))
}

/** The error and every field it names, for a place without fields of its own. */
export function errorDetails(error: unknown): string {
  const lines = error instanceof ApiError ? error.fields.map((f) => `${f.field}: ${f.detail || fieldText(f)}`) : []
  return [errorText(error), ...lines].join('\n')
}
