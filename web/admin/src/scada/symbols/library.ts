// The prototype's own symbol set, drawn flat: grey equipment, colour only for
// state. Nothing here is copied from another project.
import type { PropDef, PropValue, Shape, SymbolDef } from '../model/types'
import { caption, circle, group, line, path, rect, text } from './shapes'

const label = (value = ''): PropDef => ({ id: 'label', type: 'text', default: value })
const range = (min: number, max: number, unit: string): PropDef[] => [
  { id: 'min', type: 'number', default: min },
  { id: 'max', type: 'number', default: max },
  { id: 'unit', type: 'text', default: unit },
  { id: 'decimals', type: 'number', default: 1 },
]
const str = (p: Record<string, PropValue>, id: string) => String(p[id] ?? '')

const vertical = [
  { id: 'top', x: 0.5, y: 0, side: 'top' as const },
  { id: 'bottom', x: 0.5, y: 1, side: 'bottom' as const },
]
const horizontal = [
  { id: 'left', x: 0, y: 0.5, side: 'left' as const },
  { id: 'right', x: 1, y: 0.5, side: 'right' as const },
]
const around = [...horizontal, ...vertical]

function def(spec: Partial<SymbolDef> & Pick<SymbolDef, 'id' | 'group' | 'width' | 'height' | 'draw'>): SymbolDef {
  return { version: 1, inputs: [], props: [], actions: [], ports: [], medium: 'pipe', rules: [], ...spec }
}

const busTaps = [0.0625, 0.1875, 0.3125, 0.4375, 0.5625, 0.6875, 0.8125, 0.9375]

/** Built-in pictures of the image symbol; uploads are stored inside the screen. */
export const pictures = ['building', 'waterworks', 'plug'] as const

function picture(source: string, w: number, h: number): Shape[] {
  if (source.startsWith('data:image/')) return [{ tagName: 'image', attrs: { x: 0, y: 0, width: w, height: h, href: source, preserveAspectRatio: 'xMidYMid meet' } }]
  const frame = rect(0, 0, w, h, 's-panel', { rx: 8 })
  const ground = line(8, h - 12, w - 8, h - 12)
  if (source === 'waterworks') {
    return [frame, ground, rect(w * 0.12, h * 0.4, w * 0.3, h * 0.6 - 12, 's-body'), circle(w * 0.62, h * 0.55, h * 0.18, 's-body'),
      path(`M ${w * 0.42} ${h * 0.7} H ${w * 0.88} V ${h - 12}`), path(`M ${w * 0.15} ${h * 0.52} q ${w * 0.06} -8 ${w * 0.12} 0 t ${w * 0.12} 0`)]
  }
  if (source === 'plug') {
    return [frame, rect(w * 0.3, h * 0.25, w * 0.4, h * 0.5, 's-body', { rx: 14 }), circle(w * 0.43, h * 0.5, 6, 's-solid'), circle(w * 0.57, h * 0.5, 6, 's-solid')]
  }
  return [frame, ground, rect(w * 0.15, h * 0.35, w * 0.28, h * 0.65 - 12, 's-body'), rect(w * 0.48, h * 0.18, w * 0.36, h * 0.82 - 12, 's-body'),
    ...[0.52, 0.64, 0.76].flatMap((x) => [0.28, 0.45, 0.62].map((y) => rect(w * x, h * y, w * 0.06, h * 0.08, 's-solid')))]
}

export const symbols: SymbolDef[] = [
  def({
    id: 'breaker', group: 'electrical', width: 40, height: 70, medium: 'wire', ports: vertical,
    inputs: [{ id: 'closed', type: 'bool' }], actions: [{ id: 'toggle', kind: 'switch' }], props: [label()],
    draw: (p, w, h) => [
      line(w / 2, 0, w / 2, h * 0.22), line(w / 2, h * 0.78, w / 2, h),
      rect(w * 0.14, h * 0.22, w * 0.72, h * 0.56, 's-body', { part: 'body', rx: 3 }),
      // Shape and letter say the state too, not colour alone.
      text(w / 2, h * 0.5 + 6, 'I', 's-mark-on is-hidden', 18, 'middle', { part: 'on' }),
      text(w / 2, h * 0.5 + 6, 'O', 's-text is-hidden', 18, 'middle', { part: 'off' }),
      ...(p.label ? [text(w + 6, h / 2 + 4, str(p, 'label'), 's-caption', 13, 'start')] : []),
    ],
    rules: [
      { kind: 'class', when: { input: 'closed', is: true }, part: 'body', name: 'is-on' },
      { kind: 'class', when: { input: 'closed', is: true }, part: 'on', name: 'is-shown' },
      { kind: 'class', when: { input: 'closed', is: false }, part: 'off', name: 'is-shown' },
    ],
  }),
  def({
    id: 'disconnector', group: 'electrical', width: 40, height: 70, medium: 'wire', ports: vertical,
    inputs: [{ id: 'closed', type: 'bool' }], actions: [{ id: 'toggle', kind: 'switch' }], props: [label()],
    draw: (p, w, h) => [
      line(w / 2, 0, w / 2, h * 0.28), line(w / 2, h * 0.72, w / 2, h),
      line(w * 0.3, h * 0.28, w * 0.7, h * 0.28), circle(w / 2, h * 0.72, 3, 's-solid'),
      line(w / 2, h * 0.72, w / 2, h * 0.28, 's-blade is-hidden', { part: 'closed' }),
      line(w / 2, h * 0.72, w * 0.12, h * 0.34, 's-blade', { part: 'open' }),
      ...(p.label ? [text(w + 4, h / 2 + 4, str(p, 'label'), 's-caption', 13, 'start')] : []),
    ],
    rules: [
      { kind: 'class', when: { input: 'closed', is: true }, part: 'closed', name: 'is-shown' },
      { kind: 'class', when: { input: 'closed', is: true }, part: 'open', name: 'is-hidden' },
    ],
  }),
  def({
    id: 'transformer', group: 'electrical', width: 60, height: 90, medium: 'wire', ports: vertical,
    inputs: [{ id: 'energised', type: 'any' }], props: [label()],
    draw: (p, w, h) => [
      line(w / 2, 0, w / 2, h * 0.14), line(w / 2, h * 0.86, w / 2, h),
      circle(w / 2, h * 0.36, h * 0.22, 's-line', { part: 'high' }), circle(w / 2, h * 0.64, h * 0.22, 's-line', { part: 'low' }),
      ...(p.label ? [text(w + 2, h / 2 + 4, str(p, 'label'), 's-caption', 13, 'start')] : []),
    ],
    rules: [
      { kind: 'class', when: { input: 'energised', above: 0 }, part: 'high', name: 'is-live' },
      { kind: 'class', when: { input: 'energised', above: 0 }, part: 'low', name: 'is-live' },
    ],
  }),
  def({
    id: 'busbar', group: 'electrical', width: 480, height: 12, medium: 'wire',
    ports: busTaps.flatMap((x, i) => [
      { id: `t${i + 1}`, x, y: 0, side: 'top' as const },
      { id: `b${i + 1}`, x, y: 1, side: 'bottom' as const },
    ]),
    inputs: [{ id: 'energised', type: 'any' }], props: [label()],
    draw: (p, w, h) => [
      rect(0, 0, w, h, 's-bus', { part: 'bar', rx: 2 }),
      ...(p.label ? [text(0, -8, str(p, 'label'), 's-caption', 13, 'start')] : []),
    ],
    rules: [{ kind: 'class', when: { input: 'energised', above: 0 }, part: 'bar', name: 'is-live' }],
  }),
  def({
    id: 'meter', group: 'electrical', width: 120, height: 76, medium: 'wire', ports: vertical,
    inputs: [{ id: 'voltage', type: 'number' }, { id: 'current', type: 'number' }, { id: 'power', type: 'number' }],
    props: [label(), { id: 'decimals', type: 'number', default: 1 }],
    draw: (p, w, h) => [
      rect(0, 0, w, h, 's-panel', { rx: 8 }),
      ...(['voltage', 'current', 'power'] as const).flatMap((id, i) => [
        text(w - 34, 22 + i * 21, '---', 's-value', 15, 'end', { part: id }),
        text(w - 28, 22 + i * 21, ['V', 'A', 'kW'][i]!, 's-muted', 12, 'start'),
      ]),
      text(10, 22, 'U', 's-muted', 12, 'start'), text(10, 43, 'I', 's-muted', 12, 'start'), text(10, 64, 'P', 's-muted', 12, 'start'),
      ...caption(w, h, p.label),
    ],
    rules: [
      { kind: 'text', input: 'voltage', part: 'voltage' },
      { kind: 'text', input: 'current', part: 'current' },
      { kind: 'text', input: 'power', part: 'power' },
    ],
  }),
  def({
    id: 'pump', group: 'process', width: 70, height: 70, ports: horizontal,
    inputs: [{ id: 'running', type: 'bool' }, { id: 'fault', type: 'any' }], actions: [{ id: 'toggle', kind: 'switch' }], props: [label()],
    draw: (p, w, h) => [
      line(0, h / 2, w * 0.1, h / 2), line(w * 0.9, h / 2, w, h / 2),
      path(`M ${w * 0.24} ${h} L ${w * 0.34} ${h * 0.8} H ${w * 0.66} L ${w * 0.76} ${h} Z`, 's-body'),
      circle(w / 2, h / 2, w * 0.4, 's-body', { part: 'body' }),
      group([path(`M ${w / 2} ${h / 2 - w * 0.28} L ${w / 2 + w * 0.24} ${h / 2 + w * 0.14} L ${w / 2 - w * 0.24} ${h / 2 + w * 0.14} Z`, 's-rotor'),
        circle(w / 2, h / 2, w * 0.28, 's-ghost')], { part: 'rotor' }),
      ...caption(w, h, p.label),
    ],
    rules: [
      { kind: 'class', when: { input: 'running', is: true }, part: 'body', name: 'is-on' },
      { kind: 'class', when: { input: 'running', is: true }, part: 'rotor', name: 'is-spin' },
      { kind: 'class', when: { input: 'fault', above: 0 }, part: 'body', name: 'is-hot' },
    ],
  }),
  def({
    id: 'valve', group: 'process', width: 60, height: 56, ports: [
      { id: 'left', x: 0, y: 0.68, side: 'left' }, { id: 'right', x: 1, y: 0.68, side: 'right' },
    ],
    inputs: [{ id: 'open', type: 'bool' }], actions: [{ id: 'toggle', kind: 'switch' }], props: [label()],
    draw: (p, w, h) => [
      line(w / 2, h * 0.68, w / 2, h * 0.24), rect(w * 0.34, 0, w * 0.32, h * 0.24, 's-body'),
      path(`M 0 ${h * 0.36} L ${w / 2} ${h * 0.68} L 0 ${h} Z M ${w} ${h * 0.36} L ${w / 2} ${h * 0.68} L ${w} ${h} Z`, 's-body', { part: 'body' }),
      ...caption(w, h, p.label),
    ],
    rules: [{ kind: 'class', when: { input: 'open', is: true }, part: 'body', name: 'is-on' }],
  }),
  def({
    id: 'tank', group: 'process', width: 110, height: 150, ports: around,
    inputs: [{ id: 'level', type: 'number' }], props: [label(), ...range(0, 5, 'm')],
    draw: (p, w, h) => [
      rect(0, 0, w, h, 's-body', { rx: 10 }),
      rect(4, 4, w - 8, h - 8, 's-liquid', { part: 'liquid', rx: 6 }),
      ...[0.25, 0.5, 0.75].map((y) => line(w - 14, h * y, w - 4, h * y)),
      rect(w / 2 - 34, h / 2 - 15, 68, 30, 's-chip', { rx: 6 }),
      text(w / 2 - 4, h / 2 + 5, '---', 's-value', 15, 'middle', { part: 'value' }),
      text(w / 2 + 26, h / 2 + 5, str(p, 'unit'), 's-muted', 11),
      ...caption(w, h, p.label),
    ],
    rules: [
      { kind: 'fill', input: 'level', part: 'liquid', min: 'min', max: 'max' },
      { kind: 'text', input: 'level', part: 'value' },
    ],
  }),
  def({
    id: 'pipe', group: 'process', width: 120, height: 14, ports: horizontal, inputs: [{ id: 'flow', type: 'any' }],
    draw: (_p, w, h) => [rect(0, 0, w, h, 's-pipe'), line(0, h / 2, w, h / 2, 's-dash', { part: 'dash' })],
    rules: [{ kind: 'class', when: { input: 'flow', above: 0 }, part: 'dash', name: 'is-flow' }],
  }),
  def({
    id: 'motor', group: 'process', width: 70, height: 70, medium: 'wire', ports: [{ id: 'top', x: 0.5, y: 0, side: 'top' }],
    inputs: [{ id: 'running', type: 'bool' }], actions: [{ id: 'toggle', kind: 'switch' }], props: [label()],
    draw: (p, w, h) => [
      line(w / 2, 0, w / 2, h * 0.12), circle(w / 2, h / 2 + 2, w * 0.4, 's-body', { part: 'body' }),
      text(w / 2, h / 2 + 10, 'M', 's-text', 24, 'middle', { part: 'letter' }),
      ...caption(w, h, p.label),
    ],
    rules: [
      { kind: 'class', when: { input: 'running', is: true }, part: 'body', name: 'is-on' },
      { kind: 'class', when: { input: 'running', is: true }, part: 'letter', name: 's-mark-on' },
    ],
  }),
  def({
    id: 'fan', group: 'process', width: 70, height: 70, ports: horizontal,
    inputs: [{ id: 'running', type: 'bool' }], actions: [{ id: 'toggle', kind: 'switch' }], props: [label()],
    draw: (p, w, h) => {
      const c = w / 2
      const blade = `M ${c} ${h / 2} q ${w * 0.3} ${-h * 0.06} ${w * 0.12} ${-h * 0.34} q ${-w * 0.22} ${h * 0.04} ${-w * 0.12} ${h * 0.34} Z`
      return [
        circle(c, h / 2, w * 0.45, 's-body', { part: 'body' }),
        group([...[0, 120, 240].map((a) => path(blade, 's-rotor', { transform: `rotate(${a} ${c} ${h / 2})` })), circle(c, h / 2, w * 0.4, 's-ghost')], { part: 'rotor' }),
        circle(c, h / 2, 5, 's-body'),
        ...caption(w, h, p.label),
      ]
    },
    rules: [
      { kind: 'class', when: { input: 'running', is: true }, part: 'body', name: 'is-on' },
      { kind: 'class', when: { input: 'running', is: true }, part: 'rotor', name: 'is-spin' },
    ],
  }),
  def({
    id: 'sensor', group: 'process', width: 92, height: 54, ports: [{ id: 'bottom', x: 0.5, y: 1, side: 'bottom' }],
    inputs: [{ id: 'value', type: 'number' }], props: [label(), { id: 'code', type: 'text', default: 'TT' }, { id: 'unit', type: 'text', default: '℃' }, { id: 'decimals', type: 'number', default: 1 }],
    draw: (p, w, h) => [
      rect(0, 0, w, h - 8, 's-panel', { rx: 22 }), line(w / 2, h - 8, w / 2, h),
      text(w / 2, 17, str(p, 'code'), 's-muted', 11),
      text(w / 2 - 6, 36, '---', 's-value', 15, 'middle', { part: 'value' }), text(w - 16, 36, str(p, 'unit'), 's-muted', 11),
      ...caption(w, h, p.label),
    ],
    rules: [{ kind: 'text', input: 'value', part: 'value' }],
  }),
  def({
    id: 'lamp', group: 'display', width: 44, height: 44,
    inputs: [{ id: 'on', type: 'any' }], props: [label(), { id: 'tone', type: 'select', default: 'status', options: ['status', 'alarm'] }],
    draw: (p, w, h) => [
      circle(w / 2, h / 2, w / 2 - 2, 's-body'),
      circle(w / 2, h / 2, w / 2 - 9, p.tone === 'alarm' ? 's-lamp is-alarm' : 's-lamp', { part: 'glow' }),
      ...caption(w, h, p.label),
    ],
    rules: [{ kind: 'class', when: { input: 'on', above: 0 }, part: 'glow', name: 'is-lit' }],
  }),
  def({
    id: 'numeric', group: 'display', width: 160, height: 76,
    inputs: [{ id: 'value', type: 'number' }], actions: [{ id: 'set', kind: 'setpoint' }],
    props: [label(), { id: 'unit', type: 'text', default: '' }, { id: 'decimals', type: 'number', default: 1 }],
    draw: (p, w, h) => [
      rect(0, 0, w, h, 's-panel', { rx: 10 }),
      text(12, 22, str(p, 'label'), 's-muted', 13, 'start'),
      text(12, h - 16, '---', 's-value', 30, 'start', { part: 'value' }),
      text(w - 12, h - 16, str(p, 'unit'), 's-muted', 13, 'end'),
    ],
    rules: [{ kind: 'text', input: 'value', part: 'value' }],
  }),
  def({
    id: 'text', group: 'display', width: 220, height: 32,
    props: [{ id: 'text', type: 'text', default: 'Text' }, { id: 'size', type: 'number', default: 18 }, { id: 'align', type: 'select', default: 'start', options: ['start', 'middle', 'end'] }],
    draw: (p, w, h) => {
      const align = str(p, 'align')
      const size = Number(p.size) || 18
      return [rect(0, 0, w, h, 's-hit'), text(align === 'middle' ? w / 2 : align === 'end' ? w : 0, h / 2 + size * 0.36, str(p, 'text'), 's-title', size, align)]
    },
  }),
  def({
    id: 'gauge', group: 'display', width: 150, height: 120,
    inputs: [{ id: 'value', type: 'number' }], props: [label(), ...range(0, 100, '')],
    draw: (p, w, h) => {
      const c = w / 2
      const cy = h * 0.6
      const r = Math.min(w / 2 - 10, h * 0.55)
      const at = (deg: number) => `${c + r * Math.sin((deg * Math.PI) / 180)} ${cy - r * Math.cos((deg * Math.PI) / 180)}`
      return [
        path(`M ${at(-120)} A ${r} ${r} 0 1 1 ${at(120)}`, 's-arc'),
        group([line(c, cy, c, cy - r + 6, 's-needle')], { part: 'needle', transform: `rotate(-120 ${c} ${cy})` }),
        circle(c, cy, 5, 's-solid'),
        text(c, cy + 30, '---', 's-value', 18, 'middle', { part: 'value' }),
        text(c, cy + 46, str(p, 'unit'), 's-muted', 11),
        ...caption(w, h, p.label),
      ]
    },
    rules: [
      // The pivot matches the default size; resizing scales the whole drawing.
      { kind: 'turn', input: 'value', part: 'needle', min: 'min', max: 'max', from: -120, to: 120, cx: 75, cy: 72 },
      { kind: 'text', input: 'value', part: 'value' },
    ],
  }),
  def({
    id: 'trend', group: 'display', width: 420, height: 220, widget: 'trend',
    inputs: [{ id: 'a', type: 'number' }, { id: 'b', type: 'number' }, { id: 'c', type: 'number' }],
    props: [{ id: 'title', type: 'text', default: 'Trend' }, { id: 'style', type: 'select', default: 'line', options: ['line', 'bar'] }],
    draw: (p, w, h) => [
      rect(0, 0, w, h, 's-panel', { rx: 12 }),
      text(14, 24, str(p, 'title'), 's-title', 14, 'start'),
      p.style === 'bar'
        ? group([0.55, 0.8, 0.4, 0.7, 0.62, 0.9].map((v, i) => rect(24 + (i * (w - 40)) / 6, h - 18 - v * (h - 60), (w - 40) / 9, v * (h - 60), 's-solid')))
        : path(`M 16 ${h * 0.7} L ${w * 0.2} ${h * 0.55} L ${w * 0.38} ${h * 0.66} L ${w * 0.55} ${h * 0.4} L ${w * 0.72} ${h * 0.52} L ${w - 16} ${h * 0.36}`),
    ],
  }),
  def({
    id: 'alarms', group: 'display', width: 420, height: 220, widget: 'alarms',
    props: [{ id: 'title', type: 'text', default: 'Alarms' }],
    draw: (p, w, h) => [
      rect(0, 0, w, h, 's-panel', { rx: 12 }),
      text(14, 24, str(p, 'title'), 's-title', 14, 'start'),
      ...[0, 1, 2].flatMap((i) => [circle(22, 52 + i * 30, 5, 's-solid'), rect(36, 46 + i * 30, w * 0.6, 12, 's-ghostbar', { rx: 4 })]),
    ],
  }),
  def({
    id: 'switch', group: 'control', width: 130, height: 46,
    inputs: [{ id: 'on', type: 'bool' }], actions: [{ id: 'toggle', kind: 'switch' }], props: [label()],
    draw: (p, w, h) => [
      rect(0, 0, w, h, 's-button', { rx: h / 2 }),
      rect(8, h / 2 - 11, 42, 22, 's-body', { part: 'track', rx: 11 }),
      circle(19, h / 2, 8, 's-solid is-knob', { part: 'knob' }),
      text(58, h / 2 + 5, str(p, 'label'), 's-text', 13, 'start'),
    ],
    rules: [
      { kind: 'class', when: { input: 'on', is: true }, part: 'track', name: 'is-on' },
      { kind: 'class', when: { input: 'on', is: true }, part: 'knob', name: 'is-slid' },
    ],
  }),
  def({
    id: 'image', group: 'display', width: 200, height: 140,
    props: [{ id: 'source', type: 'image', default: 'building' }],
    draw: (p, w, h) => picture(str(p, 'source'), w, h),
  }),
]

const byId = new Map(symbols.map((s) => [s.id, s]))
export const symbolOf = (id: string): SymbolDef | undefined => byId.get(id)

/**
 * The drawing of a node. Drawings are made for the symbol's own size and scaled
 * to the node, except the ones that lay themselves out.
 */
const adaptive = new Set(['busbar', 'pipe', 'text', 'trend', 'alarms', 'image', 'numeric'])

export function drawNode(symbol: SymbolDef, props: Record<string, PropValue>, width: number, height: number): { shapes: Shape[]; scale: [number, number] } {
  if (adaptive.has(symbol.id)) return { shapes: symbol.draw(props, width, height), scale: [1, 1] }
  return { shapes: symbol.draw(props, symbol.width, symbol.height), scale: [width / symbol.width, height / symbol.height] }
}
