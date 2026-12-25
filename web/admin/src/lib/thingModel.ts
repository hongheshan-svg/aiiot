// Editing a thing model without losing what the editor does not know: every
// change starts from the object that was loaded.
import type { ThingProperty, ValueType } from '@/api/types'

export interface PropertyDraft {
  id: string
  name: string
  type: ValueType
  access: 'r' | 'rw'
  unit: string
  min: string
  max: string
  /** Values of an enum, comma separated. */
  options: string
  readService: string
  readPath: string
  writeService: string
  writeArgument: string
}

const number = (v: string) => (v.trim() === '' ? undefined : Number(v))

export function editedProperty(existing: ThingProperty | undefined, draft: PropertyDraft): ThingProperty {
  const property: ThingProperty = { ...existing, id: draft.id, name: draft.name, type: draft.type, access: draft.access }

  if (draft.unit) property.unit = draft.unit
  else delete property.unit

  delete property.min
  delete property.max
  if (draft.type === 'int' || draft.type === 'float') {
    if (number(draft.min) !== undefined) property.min = number(draft.min)
    if (number(draft.max) !== undefined) property.max = number(draft.max)
  } else delete (property as { step?: unknown }).step

  if (draft.type === 'enum') {
    const known = new Map(existing?.options?.map((o) => [o.value, o]))
    property.options = draft.options.split(',').map((o) => o.trim()).filter(Boolean).map((value) => known.get(value) ?? { value })
  } else delete property.options

  const service = draft.readService.trim()
  if (service) {
    property.read = { ...existing?.read, service }
    if (draft.readPath.trim()) property.read.path = draft.readPath.trim()
    else delete property.read.path
  } else delete property.read

  const writer = draft.writeService.trim()
  if (writer && draft.access === 'rw') property.write = { ...existing?.write, service: writer, argument: draft.writeArgument.trim() }
  else delete property.write

  return property
}
