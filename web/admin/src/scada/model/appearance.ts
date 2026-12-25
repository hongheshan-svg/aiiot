// Applies a symbol's declarative rules to its drawing.
import type { NodeState, Reading } from './binding'
import type { Condition, PropValue, Shape, SymbolDef } from './types'

function holds(when: Condition, reading: Reading | undefined): boolean {
  if (!reading || reading.value === null) return false
  if ('is' in when) return Boolean(reading.value) === when.is
  const n = Number(reading.value)
  return 'above' in when ? n > when.above : n < when.below
}

export function formatValue(reading: Reading, decimals: number): string {
  const v = reading.value
  if (reading.quality === 'bad' || v === null) return '---'
  if (typeof v === 'boolean') return v ? 'ON' : 'OFF'
  return typeof v === 'number' ? v.toFixed(decimals) : v
}

const fraction = (value: number, min: number, max: number) => (max > min ? Math.min(1, Math.max(0, (value - min) / (max - min))) : 0)

interface Change {
  classes: string[]
  attrs: Record<string, string | number>
  text?: string
}

/**
 * The drawing with state applied. Without state (in the editor) it is the
 * drawing as designed.
 */
export function applyRules(symbol: SymbolDef, shapes: Shape[], props: Record<string, PropValue>, state: NodeState | null): Shape[] {
  if (!state) return shapes
  const changes = new Map<string, Change>()
  const change = (part: string): Change => {
    let found = changes.get(part)
    if (!found) changes.set(part, (found = { classes: [], attrs: {} }))
    return found
  }
  const bound = (part: Shape[], name: string): Shape | undefined => {
    for (const s of part) {
      if (s.part === name) return s
      const inner = s.children && bound(s.children, name)
      if (inner) return inner
    }
    return undefined
  }
  for (const rule of symbol.rules) {
    if (rule.kind === 'class') {
      if (holds(rule.when, state.inputs[rule.when.input])) change(rule.part).classes.push(rule.name)
      continue
    }
    const reading = state.inputs[rule.input]
    if (!reading) continue
    if (rule.kind === 'text') {
      change(rule.part).text = formatValue(reading, Number(props.decimals ?? 1))
      continue
    }
    const share = reading.value === null ? 0 : fraction(Number(reading.value), Number(props[rule.min]), Number(props[rule.max]))
    if (rule.kind === 'turn') {
      change(rule.part).attrs.transform = `rotate(${rule.from + (rule.to - rule.from) * share} ${rule.cx} ${rule.cy})`
      continue
    }
    const shape = bound(shapes, rule.part)
    if (!shape?.attrs) continue
    const height = Number(shape.attrs.height)
    change(rule.part).attrs.height = height * share
    change(rule.part).attrs.y = Number(shape.attrs.y) + height * (1 - share)
  }
  if (!changes.size) return shapes
  const apply = (shape: Shape): Shape => {
    const c = shape.part ? changes.get(shape.part) : undefined
    const children = shape.children?.map(apply)
    if (!c) return children ? { ...shape, children } : shape
    const attrs = { ...shape.attrs, ...c.attrs }
    if (c.classes.length) attrs.class = [attrs.class, ...c.classes].filter(Boolean).join(' ')
    return { ...shape, attrs, children, textContent: c.text ?? shape.textContent }
  }
  return shapes.map(apply)
}
