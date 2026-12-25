// Small builders, so that a drawing reads as a drawing.
import type { Shape } from '../model/types'

type Extra = Partial<Pick<Shape, 'part'>> & Record<string, string | number | undefined>

function make(tagName: string, attrs: Record<string, string | number>, { part, ...more }: Extra = {}): Shape {
  return { tagName, attrs: { ...attrs, ...(more as Record<string, string | number>) }, ...(part ? { part } : {}) }
}

export const rect = (x: number, y: number, width: number, height: number, cls: string, extra?: Extra): Shape =>
  make('rect', { x, y, width, height, class: cls }, extra)
export const circle = (cx: number, cy: number, r: number, cls: string, extra?: Extra): Shape => make('circle', { cx, cy, r, class: cls }, extra)
export const line = (x1: number, y1: number, x2: number, y2: number, cls = 's-line', extra?: Extra): Shape =>
  make('line', { x1, y1, x2, y2, class: cls }, extra)
export const path = (d: string, cls = 's-line', extra?: Extra): Shape => make('path', { d, class: cls }, extra)
export const group = (children: Shape[], extra: Extra = {}): Shape => ({ ...make('g', {}, extra), children })
export const text = (x: number, y: number, content: string, cls = 's-text', size = 12, anchor = 'middle', extra?: Extra): Shape => ({
  ...make('text', { x, y, class: cls, 'font-size': size, 'text-anchor': anchor }, extra),
  textContent: content,
})
/** The name under a symbol. */
export const caption = (width: number, height: number, content: unknown): Shape[] =>
  content ? [text(width / 2, height + 15, String(content), 's-caption', 13)] : []
