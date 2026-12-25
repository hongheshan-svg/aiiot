// Seeded names and sentences exist in both languages, so that a review in
// English is not half Chinese. Real tenant data has one spelling; this is a
// convenience of the fake backend only.

class Bilingual {
  constructor(
    readonly zh: string,
    readonly en: string,
  ) {}
}

/** Typed as a string: it becomes one when it leaves the fake backend. */
export function tx(zh: string, en: string): string {
  return new Bilingual(zh, en) as unknown as string
}

/** A deep copy in one language; also keeps views from mutating the store. */
export function localize<T>(value: T, locale: string): T {
  if (value instanceof Bilingual) return (locale.startsWith('zh') ? value.zh : value.en) as T
  if (Array.isArray(value)) return value.map((v) => localize(v, locale)) as T
  if (value && typeof value === 'object') {
    return Object.fromEntries(Object.entries(value).map(([k, v]) => [k, localize(v, locale)])) as T
  }
  return value
}
