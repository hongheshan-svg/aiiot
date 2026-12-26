// The form of a service is drawn from what the server says its provider needs;
// nothing here knows a provider.
import type { ServiceField, ServiceProvider, ServiceReason } from '@/api/admin'

/** What the operator has typed or chosen, by field id. */
export type FormValues = Record<string, string | boolean>

export const SECRET_FIELD = 'secret'

export const settingFields = (p: ServiceProvider | undefined): ServiceField[] => (p?.fields ?? []).filter((f) => !f.secret)

/** Whether the field says where the server connects. */
export const isAddress = (f: ServiceField): boolean => f.type === 'url' || f.type === 'host'

export function blankValues(p: ServiceProvider | undefined): FormValues {
  return Object.fromEntries(
    settingFields(p).map((f) => [f.id, f.type === 'boolean' ? f.default === true : '']),
  )
}

/** The settings to send, and what is wrong with fields, by id, as codes. */
export function buildConfig(p: ServiceProvider | undefined, values: FormValues): { config: Record<string, unknown>; errors: Record<string, string> } {
  const config: Record<string, unknown> = {}
  const errors: Record<string, string> = {}
  for (const f of settingFields(p)) {
    const value = values[f.id]
    if (f.type === 'boolean') {
      // The default is left to the server.
      if (value !== (f.default === true)) config[f.id] = value === true
      continue
    }
    const text = typeof value === 'string' ? value.trim() : ''
    if (!text) {
      if (f.required) errors[f.id] = 'required'
      continue
    }
    if (f.type === 'integer' || f.type === 'number') {
      const number = Number(text)
      if (!Number.isFinite(number) || (f.type === 'integer' && !Number.isInteger(number))) errors[f.id] = 'invalid_format'
      else config[f.id] = number
    } else if (f.type === 'object') {
      try {
        const parsed: unknown = JSON.parse(text)
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new SyntaxError()
        config[f.id] = parsed
      } catch {
        errors[f.id] = 'invalid_format'
      }
    } else config[f.id] = text
  }
  return { config, errors }
}

/** A text of the catalog in the reader's language. */
export function localized(text: Record<string, string> | undefined, locale: string): string {
  if (!text) return ''
  const language = locale.split('-')[0]
  return text[locale] ?? Object.entries(text).find(([k]) => k.split('-')[0] === language)?.[1] ?? text['en-US'] ?? Object.values(text)[0] ?? ''
}

export const reasons: ServiceReason[] = [
  'wrong_key', 'no_permission', 'wrong_address', 'quota', 'network', 'timeout', 'unavailable', 'invalid', 'bad_response', 'unsupported',
  'failed', 'not_configured',
]
