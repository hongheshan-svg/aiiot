// Colour arithmetic of the white-label rules, ported from
// app/lib/core/theme/brand_palette.dart and tokens.dart.

export const DEFAULT_PRIMARY = '#2563eb'
export const DEFAULT_SECONDARY = '#6d4ae0'
const WHITE = '#ffffff'
const BLACK = '#000000'
const INK = '#1c1f26'
const DARK_SURFACE = '#1a1d24'

function rgb(hex: string): [number, number, number] {
  const n = Number.parseInt(hex.slice(1), 16)
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255]
}

/** `color` with `amount` (0 to 1) of `other` mixed in. */
export function mix(color: string, other: string, amount: number): string {
  const a = rgb(color)
  const b = rgb(other)
  return `#${a.map((v, i) => Math.round(v + (b[i]! - v) * amount).toString(16).padStart(2, '0')).join('')}`
}

function luminance(hex: string): number {
  const [r, g, b] = rgb(hex).map((v) => {
    const c = v / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }) as [number, number, number]
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

export function contrast(a: string, b: string): number {
  const [low, high] = [luminance(a), luminance(b)].sort((x, y) => x - y) as [number, number]
  return (high + 0.05) / (low + 0.05)
}

export function textOn(fill: string): string {
  if (contrast(fill, WHITE) >= 4.5) return WHITE
  if (contrast(fill, INK) >= 4.5) return INK
  return BLACK
}

export function readable(color: string, background: string, towards = BLACK): string {
  let result = color
  for (let step = 1; step <= 20 && contrast(result, background) < 4.5; step++) {
    result = mix(color, towards, step / 20)
  }
  return result
}

/** The CSS variables that depend on the brand, Element Plus's included. */
export function brandVariables(primary: string, secondary: string, dark: boolean): Record<string, string> {
  const surface = dark ? DARK_SURFACE : WHITE
  const isDefault = primary.toLowerCase() === DEFAULT_PRIMARY
  const light = isDefault ? '#5b9bff' : mix(primary, WHITE, 0.25)
  const vars: Record<string, string> = {
    '--c-primary': primary,
    '--c-on-primary': textOn(primary),
    '--c-primary-text': readable(primary, surface, dark ? WHITE : BLACK),
    '--c-primary-tint': dark ? mix(primary, surface, 0.75) : isDefault ? '#e6eeff' : mix(primary, WHITE, 0.88),
    '--c-accent': dark ? mix(secondary, WHITE, 0.3) : secondary,
    '--logo-gradient': `linear-gradient(135deg, ${primary}, ${isDefault ? '#5b8dff' : mix(primary, WHITE, 0.25)})`,
    '--tone-blue': `linear-gradient(160deg, ${light}, ${primary})`,
    '--el-color-primary': primary,
    '--el-color-primary-dark-2': mix(primary, dark ? WHITE : BLACK, 0.2),
  }
  // Element Plus builds hover and disabled states from these steps.
  for (const step of [3, 5, 7, 8, 9]) {
    vars[`--el-color-primary-light-${step}`] = mix(primary, surface, step / 10)
  }
  return vars
}
