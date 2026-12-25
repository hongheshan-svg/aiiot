import { h, type VNode } from 'vue'
import type { Shape } from '../model/types'

/** Text content and attributes only: nothing from a document becomes markup. */
export function renderShapes(shapes: Shape[]): VNode[] {
  return shapes.map((s, i) => h(s.tagName, { key: s.part ?? i, ...s.attrs }, s.children ? renderShapes(s.children) : s.textContent))
}
