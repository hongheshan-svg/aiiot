// What the app makes of a product's display settings, so that the console can
// show it while it is being edited. The rules are those of the server
// (internal/product/display.go); what only the server knows, the built-in
// defaults of its categories, is not reproduced.
import type { Display, ThingModel, ThingProperty, ThingService, Presentation } from '@/api/types'
import { pickText } from '@/lib/localized'

export const MAX_CARD = 3
export const MAX_SECTIONS = 16

/** What the words are when nobody wrote any, in the reader's language. */
export interface FallbackWords {
  thing: string
  bind: string
  unbind: string
  /** The tenant's own name of the category, if it is one. */
  category?: string
  /** "Add {thing}" and "Remove {thing}", for a tenant's category. */
  named: (kind: 'bind' | 'unbind', thing: string) => string
  status: string
  controls: string
  actions: string
}

export interface LookSection {
  title: string
  properties: ThingProperty[]
  services: ThingService[]
  trend: boolean
}

export interface Look {
  thing: string
  bind: string
  unbind: string
  card: ThingProperty[]
  sections: LookSection[]
}

/** The name a person gave it: the display settings, else the model; else the id. */
function named<T extends { id: string; name: string }>(item: T, set: Record<string, string> | undefined, locale: string): T {
  return { ...item, name: pickText(set, locale) || item.name || item.id }
}

export function propertyNamed(p: ThingProperty, display: Display, locale: string): ThingProperty {
  const hint = display.properties?.[p.id]
  const options = p.options?.map((o) => ({ ...o, name: pickText(hint?.options?.[o.value], locale) || o.name || o.value }))
  return { ...named(p, hint?.name, locale), options }
}

/** The card: the settings', else what the console lists or marks key, else the first of the model. */
export function cardIds(display: Display, model: ThingModel, presentation: Presentation): string[] {
  const usable = model.properties.filter((p) => p.type !== 'json').map((p) => p.id)
  const take = (ids: string[]) => [...new Set(ids)].filter((id) => usable.includes(id)).slice(0, MAX_CARD)
  if (display.card) return take(display.card)
  const chosen = take([
    ...usable.filter((id) => presentation[id]?.list),
    ...usable.filter((id) => presentation[id]?.key),
  ])
  return chosen.length ? chosen : take(usable)
}

const trendable = (p: ThingProperty) => p.type === 'int' || p.type === 'float' || p.type === 'bool'

export function lookOf(display: Display, model: ThingModel, presentation: Presentation, words: FallbackWords, locale: string): Look {
  const word = (kind: 'thing' | 'bind' | 'unbind') => {
    const own = pickText(display.words?.[kind], locale)
    if (own) return own
    if (!words.category) return words[kind]
    return kind === 'thing' ? words.category : words.named(kind, words.category)
  }
  const properties = model.properties.map((p) => propertyNamed(p, display, locale))
  const services = model.services.filter((s) => !s.hidden)
  const serviceNamed = (s: ThingService) => named(s, display.services?.[s.id]?.name, locale)
  const known = <T extends { id: string }>(ids: string[] | undefined, among: T[]) =>
    (ids ?? []).flatMap((id) => among.filter((x) => x.id === id))

  let sections: LookSection[]
  if (display.sections) {
    sections = display.sections.map((s) => ({
      title: pickText(s.title, locale),
      properties: known(s.properties, properties),
      services: known(s.services, services).map(serviceNamed),
      trend: !!s.trend,
    }))
  } else {
    const status = properties.filter((p) => p.access === 'r')
    sections = [
      { title: words.status, properties: status, services: [], trend: status.some(trendable) },
      { title: words.controls, properties: properties.filter((p) => p.access === 'rw'), services: [], trend: false },
      // A service nobody named stays off the page that the server makes up.
      {
        title: words.actions,
        properties: [],
        services: services.map(serviceNamed).filter((s) => s.name !== s.id),
        trend: false,
      },
    ]
  }
  return {
    thing: word('thing'),
    bind: word('bind'),
    unbind: word('unbind'),
    card: known(cardIds(display, model, presentation), properties),
    sections: sections.filter((s) => s.properties.length + s.services.length > 0),
  }
}

/** The generated sections as settings, to start arranging them from. */
export function generatedSections(model: ThingModel, titles: (kind: 'status' | 'controls' | 'actions') => Record<string, string>) {
  const status = model.properties.filter((p) => p.access === 'r')
  return [
    { title: titles('status'), properties: status.map((p) => p.id), services: [] as string[], trend: status.some(trendable) },
    { title: titles('controls'), properties: model.properties.filter((p) => p.access === 'rw').map((p) => p.id), services: [] as string[], trend: false },
    { title: titles('actions'), properties: [] as string[], services: model.services.filter((s) => !s.hidden && s.name !== s.id).map((s) => s.id), trend: false },
  ].filter((s) => s.properties.length + s.services.length > 0)
}

const filled = <T extends object>(o: T): T | undefined => (Object.values(o).some((v) => v !== undefined) ? o : undefined)

/**
 * The settings as they are stored: references the thing model no longer has are
 * dropped (the server refuses them), and so is what says nothing. With
 * `discovers`, a service the model does not declare may be a device tool.
 */
export function cleanDisplay(display: Display, model: ThingModel, discovers: boolean): Display {
  const properties = new Map(model.properties.map((p) => [p.id, p]))
  const hidden = new Set(model.services.filter((s) => s.hidden).map((s) => s.id))
  const declared = new Set(model.services.map((s) => s.id))
  const callable = (id: string) => !hidden.has(id) && (declared.has(id) || discovers)
  const entries = <T extends object>(map: Record<string, T> | undefined, keep: (id: string) => boolean, tidy: (id: string, value: T) => T) => {
    const out = Object.entries(map ?? {}).flatMap(([id, value]) => {
      const kept = keep(id) ? filled(tidy(id, value)) : undefined
      return kept ? [[id, kept] as const] : []
    })
    return out.length ? Object.fromEntries(out) : undefined
  }
  const out: Display = {
    module: display.module?.trim() || undefined,
    icon: display.icon?.trim() || undefined,
    accent_color: display.accent_color?.trim() || undefined,
    words: display.words && filled({ thing: display.words.thing, bind: display.words.bind, unbind: display.words.unbind }),
    card: display.card?.filter((id) => properties.has(id) && properties.get(id)!.type !== 'json').slice(0, MAX_CARD),
    sections: display.sections
      ?.map((s) => ({
        ...s,
        properties: s.properties?.filter((id) => properties.has(id)),
        services: s.services?.filter(callable),
      }))
      // The server refuses a section with nothing in it.
      .filter((s) => (s.properties?.length ?? 0) + (s.services?.length ?? 0) > 0),
    properties: entries(display.properties, (id) => properties.has(id), (id, h) => {
      const values = new Set(properties.get(id)!.options?.map((o) => o.value))
      const options = entries(h.options as Record<string, Record<string, string>> | undefined, (v) => values.has(v), (_, text) => text)
      return { confirm: properties.get(id)!.access === 'rw' ? h.confirm : undefined, name: h.name, options }
    }),
    services: entries(display.services, callable, (_, h) => ({
      widget: h.widget || undefined, confirm: h.confirm, name: h.name, description: h.description, arguments: h.arguments,
    })),
  }
  return JSON.parse(JSON.stringify(out)) as Display
}
