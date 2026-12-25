// Pure operations on a screen document. None changes its argument.
import {
  SCHEMA_VERSION,
  type LinkEnd,
  type Point,
  type PortDef,
  type Screen,
  type ScreenDocument,
  type ScreenKind,
  type ScreenLink,
  type ScreenNode,
  type SymbolDef,
  type Version,
} from './types'

let counter = 0
export const newId = (prefix: string): string => `${prefix}-${Date.now().toString(36)}-${(counter++).toString(36)}`

export function emptyDocument(kind: ScreenKind): ScreenDocument {
  return {
    schema: SCHEMA_VERSION,
    kind,
    width: kind === 'wall' ? 1920 : 1200,
    height: kind === 'wall' ? 1080 : 720,
    roles: [],
    layers: [{ id: 'main', name: '1', visible: true, locked: false }],
    nodes: [],
    links: [],
  }
}

export function createNode(symbol: SymbolDef, at: Point, layer: string, extra: Partial<ScreenNode> = {}): ScreenNode {
  return {
    id: newId('n'),
    symbol: symbol.id,
    symbolVersion: symbol.version,
    x: at.x,
    y: at.y,
    width: symbol.width,
    height: symbol.height,
    rotation: 0,
    layer,
    group: null,
    props: Object.fromEntries(symbol.props.map((p) => [p.id, p.default])),
    inputs: {},
    actions: {},
    ...extra,
  }
}

export const clone = <T>(value: T): T => JSON.parse(JSON.stringify(value)) as T

/** A node brings the rest of its group with it. */
export function withGroups(doc: ScreenDocument, ids: readonly string[]): string[] {
  const wanted = new Set(ids)
  const groups = new Set(doc.nodes.filter((n) => wanted.has(n.id) && n.group).map((n) => n.group))
  for (const n of doc.nodes) if (n.group && groups.has(n.group)) wanted.add(n.id)
  return [...wanted]
}

export function updateNode(doc: ScreenDocument, id: string, patch: Partial<ScreenNode>): ScreenDocument {
  return { ...doc, nodes: doc.nodes.map((n) => (n.id === id ? { ...n, ...patch } : n)) }
}

export function updateNodes(doc: ScreenDocument, ids: readonly string[], patch: (n: ScreenNode) => Partial<ScreenNode>): ScreenDocument {
  const wanted = new Set(ids)
  return { ...doc, nodes: doc.nodes.map((n) => (wanted.has(n.id) ? { ...n, ...patch(n) } : n)) }
}

/** Removing a node removes the lines attached to it. */
export function remove(doc: ScreenDocument, ids: readonly string[]): ScreenDocument {
  const gone = new Set(ids)
  return {
    ...doc,
    nodes: doc.nodes.filter((n) => !gone.has(n.id)),
    links: doc.links.filter((l) => !gone.has(l.id) && !gone.has(l.from.node) && !gone.has(l.to.node)),
  }
}

export interface Clipping {
  nodes: ScreenNode[]
  links: ScreenLink[]
}

/** The nodes and the lines that run between them. */
export function copy(doc: ScreenDocument, ids: readonly string[]): Clipping {
  const wanted = new Set(withGroups(doc, ids))
  return clone({
    nodes: doc.nodes.filter((n) => wanted.has(n.id)),
    links: doc.links.filter((l) => wanted.has(l.from.node) && wanted.has(l.to.node)),
  })
}

export function paste(doc: ScreenDocument, clip: Clipping, offset: number, layer: string): { document: ScreenDocument; ids: string[] } {
  const nodeIds = new Map(clip.nodes.map((n) => [n.id, newId('n')]))
  const groups = new Map<string, string>()
  const nodes = clip.nodes.map((n) => {
    if (n.group && !groups.has(n.group)) groups.set(n.group, newId('g'))
    return { ...clone(n), id: nodeIds.get(n.id)!, x: n.x + offset, y: n.y + offset, layer, group: n.group ? groups.get(n.group)! : null }
  })
  const links = clip.links.map((l) => ({
    ...clone(l),
    id: newId('l'),
    layer,
    from: { ...l.from, node: nodeIds.get(l.from.node)! },
    to: { ...l.to, node: nodeIds.get(l.to.node)! },
    vertices: l.vertices.map((p) => ({ x: p.x + offset, y: p.y + offset })),
  }))
  return { document: { ...doc, nodes: [...doc.nodes, ...nodes], links: [...doc.links, ...links] }, ids: nodes.map((n) => n.id) }
}

export function group(doc: ScreenDocument, ids: readonly string[]): ScreenDocument {
  const members = withGroups(doc, ids)
  if (members.length < 2) return doc
  const id = newId('g')
  return updateNodes(doc, members, () => ({ group: id }))
}

export function ungroup(doc: ScreenDocument, ids: readonly string[]): ScreenDocument {
  return updateNodes(doc, withGroups(doc, ids), () => ({ group: null }))
}

export type Alignment = 'left' | 'center' | 'right' | 'top' | 'middle' | 'bottom' | 'across' | 'down'

export function align(doc: ScreenDocument, ids: readonly string[], how: Alignment): ScreenDocument {
  const nodes = doc.nodes.filter((n) => ids.includes(n.id))
  if (nodes.length < 2) return doc
  const left = Math.min(...nodes.map((n) => n.x))
  const right = Math.max(...nodes.map((n) => n.x + n.width))
  const top = Math.min(...nodes.map((n) => n.y))
  const bottom = Math.max(...nodes.map((n) => n.y + n.height))
  if (how === 'across' || how === 'down') {
    // Equal gaps between neighbours; the outermost two stay.
    if (nodes.length < 3) return doc
    const [pos, size] = how === 'across' ? (['x', 'width'] as const) : (['y', 'height'] as const)
    const sorted = [...nodes].sort((a, b) => a[pos] - b[pos])
    const span = (how === 'across' ? right - left : bottom - top) - sorted.reduce((sum, n) => sum + n[size], 0)
    const gap = span / (sorted.length - 1)
    let at = how === 'across' ? left : top
    const places = new Map<string, number>()
    for (const n of sorted) {
      places.set(n.id, Math.round(at))
      at += n[size] + gap
    }
    return updateNodes(doc, ids, (n) => ({ [pos]: places.get(n.id)! }))
  }
  return updateNodes(doc, ids, (n) => {
    if (how === 'left') return { x: left }
    if (how === 'right') return { x: right - n.width }
    if (how === 'center') return { x: Math.round((left + right - n.width) / 2) }
    if (how === 'top') return { y: top }
    if (how === 'bottom') return { y: bottom - n.height }
    return { y: Math.round((top + bottom - n.height) / 2) }
  })
}

export type Restack = 'front' | 'back' | 'forward' | 'backward'

export function restack(doc: ScreenDocument, ids: readonly string[], how: Restack): ScreenDocument {
  const chosen = new Set(ids)
  const nodes = [...doc.nodes]
  if (how === 'front' || how === 'back') {
    const picked = nodes.filter((n) => chosen.has(n.id))
    const rest = nodes.filter((n) => !chosen.has(n.id))
    return { ...doc, nodes: how === 'front' ? [...rest, ...picked] : [...picked, ...rest] }
  }
  const step = how === 'forward' ? 1 : -1
  const order = how === 'forward' ? nodes.map((_, i) => nodes.length - 1 - i) : nodes.map((_, i) => i)
  for (const i of order) {
    const here = nodes[i]!
    const there = nodes[i + step]
    if (there && chosen.has(here.id) && !chosen.has(there.id)) {
      nodes[i] = there
      nodes[i + step] = here
    }
  }
  return { ...doc, nodes }
}

/** Nodes in drawing order: layer by layer, hidden layers left out. */
export function drawingOrder(doc: ScreenDocument): ScreenNode[] {
  return doc.layers.filter((l) => l.visible).flatMap((l) => doc.nodes.filter((n) => n.layer === l.id))
}

const directions = { top: { x: 0, y: -1 }, right: { x: 1, y: 0 }, bottom: { x: 0, y: 1 }, left: { x: -1, y: 0 } }

/** Where a port is once the node is placed and turned, and which way it points. */
export function portPoint(node: ScreenNode, port: PortDef): { at: Point; out: Point } {
  const angle = (node.rotation * Math.PI) / 180
  const cos = Math.cos(angle)
  const sin = Math.sin(angle)
  const turn = (p: Point): Point => ({ x: p.x * cos - p.y * sin, y: p.x * sin + p.y * cos })
  const centre = { x: node.x + node.width / 2, y: node.y + node.height / 2 }
  const local = turn({ x: (port.x - 0.5) * node.width, y: (port.y - 0.5) * node.height })
  const out = turn(directions[port.side])
  return {
    at: { x: Math.round(centre.x + local.x), y: Math.round(centre.y + local.y) },
    out: { x: Math.round(out.x), y: Math.round(out.y) },
  }
}

const STUB = 16

/** A right-angled route between two ports, or through the corners placed by hand. */
export function route(from: { at: Point; out: Point }, to: { at: Point; out: Point }, vertices: readonly Point[]): Point[] {
  if (vertices.length) return [from.at, ...vertices, to.at]
  const a = { x: from.at.x + from.out.x * STUB, y: from.at.y + from.out.y * STUB }
  const b = { x: to.at.x + to.out.x * STUB, y: to.at.y + to.out.y * STUB }
  const aFlat = from.out.x !== 0
  const bFlat = to.out.x !== 0
  let corners: Point[]
  if (aFlat && bFlat) {
    const x = Math.round((a.x + b.x) / 2)
    corners = [{ x, y: a.y }, { x, y: b.y }]
  } else if (!aFlat && !bFlat) {
    const y = Math.round((a.y + b.y) / 2)
    corners = [{ x: a.x, y }, { x: b.x, y }]
  } else corners = [aFlat ? { x: b.x, y: a.y } : { x: a.x, y: b.y }]
  const points = [from.at, a, ...corners, b, to.at]
  // Drop repeats and points in the middle of a straight run.
  const distinct = points.filter((p, i) => !i || p.x !== points[i - 1]!.x || p.y !== points[i - 1]!.y)
  return distinct.filter((p, i) => {
    const prev = distinct[i - 1]
    const next = distinct[i + 1]
    return !prev || !next || !((prev.x === p.x && p.x === next.x) || (prev.y === p.y && p.y === next.y))
  })
}

export function linkPoints(doc: ScreenDocument, link: ScreenLink, symbols: (id: string) => SymbolDef | undefined): Point[] | null {
  const end = (e: LinkEnd) => {
    const node = doc.nodes.find((n) => n.id === e.node)
    const port = node && symbols(node.symbol)?.ports.find((p) => p.id === e.port)
    return node && port ? portPoint(node, port) : null
  }
  const from = end(link.from)
  const to = end(link.to)
  return from && to ? route(from, to, link.vertices) : null
}

/** What is wrong with a stored document; empty when it can be used. */
export function validate(doc: ScreenDocument, symbols: (id: string) => SymbolDef | undefined): string[] {
  const problems: string[] = []
  if (doc.schema !== SCHEMA_VERSION) problems.push(`schema ${String(doc.schema)} is not supported`)
  const roles = new Set(doc.roles.map((r) => r.id))
  const layers = new Set(doc.layers.map((l) => l.id))
  const ids = new Set<string>()
  for (const item of [...doc.nodes, ...doc.links]) {
    if (ids.has(item.id)) problems.push(`duplicate id ${item.id}`)
    ids.add(item.id)
    if (!layers.has(item.layer)) problems.push(`${item.id}: unknown layer`)
  }
  for (const n of doc.nodes) {
    const symbol = symbols(n.symbol)
    if (!symbol) {
      problems.push(`${n.id}: unknown symbol ${n.symbol}`)
      continue
    }
    for (const [input, b] of Object.entries(n.inputs)) {
      if (!symbol.inputs.some((i) => i.id === input)) problems.push(`${n.id}: unknown input ${input}`)
      if (!roles.has(b.role)) problems.push(`${n.id}: unknown role ${b.role}`)
    }
    for (const [action, b] of Object.entries(n.actions)) {
      if (!symbol.actions.some((a) => a.id === action)) problems.push(`${n.id}: unknown action ${action}`)
      if (!roles.has(b.role)) problems.push(`${n.id}: unknown role ${b.role}`)
    }
  }
  for (const l of doc.links) {
    if (!linkPoints(doc, l, symbols)) problems.push(`${l.id}: an end is not connected`)
  }
  return problems
}

export function freeze<T>(value: T): T {
  if (value && typeof value === 'object') {
    Object.values(value).forEach(freeze)
    Object.freeze(value)
  }
  return value
}

/** Adds a version holding a frozen copy of the draft. */
export function publish(screen: Screen, at: string): Screen {
  const number = (screen.versions.at(-1)?.number ?? 0) + 1
  const version: Version = freeze({ number, publishedAt: at, document: clone(screen.draft) })
  return { ...screen, dirty: false, updatedAt: at, versions: [...screen.versions, version] }
}

/** Undo and redo over whole documents; they are small and immutable. */
export class History {
  private past: ScreenDocument[] = []
  private future: ScreenDocument[] = []
  constructor(
    public present: ScreenDocument,
    private readonly limit = 100,
  ) {}

  get canUndo(): boolean {
    return this.past.length > 0
  }
  get canRedo(): boolean {
    return this.future.length > 0
  }
  commit(next: ScreenDocument): boolean {
    if (next === this.present || JSON.stringify(next) === JSON.stringify(this.present)) return false
    this.past = [...this.past, this.present].slice(-this.limit)
    this.present = next
    this.future = []
    return true
  }
  undo(): ScreenDocument {
    const previous = this.past.pop()
    if (previous) {
      this.future.push(this.present)
      this.present = previous
    }
    return this.present
  }
  redo(): ScreenDocument {
    const next = this.future.pop()
    if (next) {
      this.past.push(this.present)
      this.present = next
    }
    return this.present
  }
}
