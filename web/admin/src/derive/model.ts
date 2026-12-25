// What the console makes of a thing model and its presentation hints. Every
// page that is generated (lists, headers, dashboards, the preview) asks here.
import type { Presentation, Product, PropertyHint, ThingModel, ThingProperty, Widget } from '@/api/types'

export const isNumeric = (p: ThingProperty): boolean => p.type === 'int' || p.type === 'float'
export const hasRange = (p: ThingProperty): boolean => p.min !== undefined && p.max !== undefined

export function defaultWidget(p: ThingProperty): Widget {
  if (p.type === 'bool') return p.access === 'rw' ? 'switch' : 'state'
  if (isNumeric(p)) return hasRange(p) ? 'gauge' : 'number'
  return 'state'
}

/** A widget a property can be shown as; a gauge needs a range. */
export function widgetsFor(p: ThingProperty): Widget[] {
  if (p.type === 'bool') return p.access === 'rw' ? ['switch', 'state'] : ['state']
  if (isNumeric(p)) return hasRange(p) ? ['gauge', 'number'] : ['number']
  return ['state']
}

export type ShownProperty = ThingProperty & Required<Pick<PropertyHint, 'key' | 'list' | 'widget' | 'aggregate'>>

/**
 * Every property with its hints filled in. A model nobody has configured still
 * gives a usable console: its first three values are key, the first two listed.
 */
export function shownProperties(model: ThingModel, presentation: Presentation): ShownProperty[] {
  const configured = model.properties.some((p) => presentation[p.id]?.key !== undefined || presentation[p.id]?.list !== undefined)
  let shown = 0
  return model.properties.map((p) => {
    const hint = presentation[p.id] ?? {}
    const index = p.type === 'json' ? 99 : shown++
    const wanted = hint.widget && widgetsFor(p).includes(hint.widget) ? hint.widget : defaultWidget(p)
    return {
      ...p,
      key: configured ? !!hint.key : index < 3,
      list: configured ? !!hint.list : index < 2,
      widget: wanted,
      aggregate: hint.aggregate ?? (/^(W|kW|Wh|kWh|MB|L|m³)$/.test(p.unit ?? '') ? 'sum' : 'avg'),
    }
  })
}

type Shaped = Pick<Product, 'thing_model' | 'presentation'>

export const keyProperties = (p: Shaped): ShownProperty[] => shownProperties(p.thing_model, p.presentation).filter((x) => x.key)
export const listProperties = (p: Shaped): ShownProperty[] => shownProperties(p.thing_model, p.presentation).filter((x) => x.list)
/** The one switch a header offers: the first writable on/off value. */
export const mainSwitch = (p: Shaped): ShownProperty | undefined =>
  shownProperties(p.thing_model, p.presentation).find((x) => x.type === 'bool' && x.access === 'rw')

export interface Figure {
  id: string
  property: ShownProperty
  /** Name of the value in the line's metrics. */
  metric: string
  kind: 'sum' | 'avg' | 'on'
}

/** Dashboard figures: key numbers added up, key switches counted. */
export function dashboardFigures(products: Shaped[]): Figure[] {
  const found = new Map<string, Figure>()
  for (const p of products.flatMap(keyProperties)) {
    if (found.has(p.id)) continue
    if (isNumeric(p)) found.set(p.id, { id: p.id, property: p, metric: `${p.aggregate}.${p.id}`, kind: p.aggregate })
    else if (p.type === 'bool') found.set(p.id, { id: p.id, property: p, metric: `on.${p.id}`, kind: 'on' })
  }
  return [...found.values()]
}

/** Columns of all the products of a line, each property once. */
export function lineColumns(products: Shaped[]): ShownProperty[] {
  const found = new Map<string, ShownProperty>()
  for (const p of products.flatMap(listProperties)) if (!found.has(p.id)) found.set(p.id, p)
  return [...found.values()]
}

function hash(text: string): number {
  let h = 2166136261
  for (let i = 0; i < text.length; i++) h = Math.imul(h ^ text.charCodeAt(i), 16777619)
  return h >>> 0
}

/** A plausible value for a property, the same for the same seed. */
export function sampleValue(spec: ThingProperty, seed: string): number | boolean | string {
  const share = (hash(seed) % 1000) / 1000
  if (spec.type === 'bool') return share > 0.3
  if (spec.type === 'enum') return spec.options?.[Math.floor(share * spec.options.length)]?.value ?? 'auto'
  if (spec.type === 'string') return 'OK'
  if (spec.type === 'json') return '{}'
  const min = spec.min ?? 0
  const max = spec.max ?? min + 100
  const value = min + (max - min) * (0.25 + share * 0.5)
  return spec.type === 'int' ? Math.round(value) : Math.round(value * 10) / 10
}
