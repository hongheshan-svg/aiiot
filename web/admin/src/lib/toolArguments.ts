// The form for calling a service, built from its input schema (JSON Schema).
// What the form cannot express is entered as JSON.

export type FieldKind = 'string' | 'enum' | 'integer' | 'number' | 'boolean' | 'json'

export interface ArgumentField {
  name: string
  kind: FieldKind
  required: boolean
  description: string
  options: (string | number)[]
  minimum?: number
  maximum?: number
}

/**
 * The fields of a schema; an empty list is a service without arguments, and
 * null is one whose arguments the schema does not describe.
 */
export function argumentFields(schema: Record<string, unknown> | undefined): ArgumentField[] | null {
  if (!schema) return []
  const properties = schema.properties
  if (!properties || typeof properties !== 'object') return null
  const required = Array.isArray(schema.required) ? schema.required : []
  return Object.entries(properties as Record<string, Record<string, unknown>>).map(([name, spec]) => {
    const options = Array.isArray(spec?.enum) ? spec.enum.filter((v): v is string | number => typeof v === 'string' || typeof v === 'number') : []
    const type = spec?.type
    const kind: FieldKind = options.length
      ? 'enum'
      : type === 'integer' || type === 'number' || type === 'boolean' || type === 'string'
        ? type
        : 'json'
    const field: ArgumentField = { name, kind, required: required.includes(name), description: typeof spec?.description === 'string' ? spec.description : '', options }
    if (typeof spec?.minimum === 'number') field.minimum = spec.minimum
    if (typeof spec?.maximum === 'number') field.maximum = spec.maximum
    return field
  })
}

export interface Problem {
  key: 'required' | 'badNumber' | 'badInteger' | 'belowMin' | 'aboveMax' | 'badJson'
  n?: number
}

/** What was typed, as arguments. A field left empty is not sent. */
export function buildArguments(fields: ArgumentField[], draft: Record<string, unknown>): { args: Record<string, unknown>; problems: Record<string, Problem> } {
  const args: Record<string, unknown> = {}
  const problems: Record<string, Problem> = {}
  for (const f of fields) {
    const value = draft[f.name]
    if (value === undefined || value === null || (typeof value === 'string' && value.trim() === '')) {
      if (f.required) problems[f.name] = { key: 'required' }
      continue
    }
    if (f.kind === 'integer' || f.kind === 'number') {
      const n = Number(value)
      if (!Number.isFinite(n)) problems[f.name] = { key: 'badNumber' }
      else if (f.kind === 'integer' && !Number.isInteger(n)) problems[f.name] = { key: 'badInteger' }
      else if (f.minimum !== undefined && n < f.minimum) problems[f.name] = { key: 'belowMin', n: f.minimum }
      else if (f.maximum !== undefined && n > f.maximum) problems[f.name] = { key: 'aboveMax', n: f.maximum }
      else args[f.name] = n
    } else if (f.kind === 'json') {
      try {
        args[f.name] = JSON.parse(String(value))
      } catch {
        problems[f.name] = { key: 'badJson' }
      }
    } else args[f.name] = value
  }
  return { args, problems }
}
