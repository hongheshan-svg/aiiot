// A large synthetic screen for measuring the runtime.
import { createNode, emptyDocument } from './document'
import type { LiveFrame, ScreenDocument, SymbolDef } from './types'

/** `count` symbols on a grid; `animated` of them are running pumps. */
export function probeScreen(count: number, animated: number, symbol: (id: string) => SymbolDef | undefined): ScreenDocument {
  const doc = emptyDocument('wall')
  const columns = 50
  const cell = { w: doc.width / columns, h: doc.height / Math.ceil(count / columns) }
  const kinds = ['numeric', 'breaker', 'lamp', 'valve', 'tank']
  doc.roles = [{ id: 'r', label: 'probe', product: 'probe' }]
  for (let i = 0; i < count; i++) {
    // Spread the moving ones over the whole screen.
    const moving = Math.floor((i * animated) / count) !== Math.floor(((i + 1) * animated) / count)
    const kind = symbol(moving ? 'pump' : kinds[i % kinds.length]!)!
    const scale = Math.min((cell.w - 4) / kind.width, (cell.h - 4) / kind.height)
    const node = createNode(kind, { x: (i % columns) * cell.w, y: Math.floor(i / columns) * cell.h }, 'main', {
      id: `p${i}`,
      width: kind.width * scale,
      height: kind.height * scale,
    })
    const input = kind.inputs[0]!
    node.inputs[input.id] = { role: 'r', property: moving ? 'on' : input.type === 'number' ? `n${i % 40}` : `b${i % 40}` }
    doc.nodes.push(node)
  }
  return doc
}

export function probeFrame(tick: number): LiveFrame {
  const time = Date.now()
  const values: LiveFrame['devices'][string]['values'] = { on: { value: true, quality: 'good', time } }
  for (let i = 0; i < 40; i++) {
    values[`n${i}`] = { value: ((tick * 7 + i * 3) % 50) / 10, quality: 'good', time }
    values[`b${i}`] = { value: (tick + i) % 2 === 0, quality: 'good', time }
  }
  return { time, devices: { d: { online: true, values } }, alarms: [], history: {} }
}
