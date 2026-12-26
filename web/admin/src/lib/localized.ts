// Texts an operator writes in several languages, by BCP 47 tag.

const primary = (tag: string) => tag.split('-')[0]!.toLowerCase()

/**
 * The tag of a text that serves a language: the same one, else one of the same
 * primary language. This is how the server chooses, too.
 */
export function tagOf(text: Record<string, string> | undefined, locale: string): string | undefined {
  const tags = Object.keys(text ?? {}).sort()
  return tags.find((t) => t === locale) ?? tags.find((t) => primary(t) === primary(locale))
}

/** The text for a reader: their language, English, else the first one written. */
export function pickText(text: Record<string, string> | undefined, locale: string): string {
  const tags = Object.keys(text ?? {}).sort()
  const tag = tagOf(text, locale) ?? tagOf(text, 'en') ?? tags[0]
  return tag ? (text![tag] ?? '') : ''
}

/**
 * `text` with the words of one language replaced, or dropped when empty. The tag
 * already in use for that language is kept; the others are untouched.
 */
export function withText(text: Record<string, string> | undefined, locale: string, value: string): Record<string, string> | undefined {
  const out = { ...text }
  const tag = tagOf(out, locale) ?? locale
  if (value.trim()) out[tag] = value
  else delete out[tag]
  return Object.keys(out).length ? out : undefined
}
