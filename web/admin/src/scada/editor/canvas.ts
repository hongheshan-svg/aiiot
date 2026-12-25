// The editing canvas: AntV X6 as a view of our document. It never owns the
// truth; what the user does on it is read back into a new document.
import { Graph, Selection, Snapline, Transform, type Edge, type Node, type NodeMetadata } from '@antv/x6'
import { drawingOrder, newId, portPoint, route, withGroups } from '../model/document'
import type { Point, ScreenDocument, ScreenLink, ScreenNode, Shape } from '../model/types'
import { drawNode, symbolOf } from '../symbols/library'

const SHAPE = 'aiiot-symbol'
Graph.registerNode(SHAPE, {}, true)

type Markup = Exclude<NonNullable<NodeMetadata['markup']>, string>
type MarkupItem = Extract<Markup, unknown[]>[number]

const toMarkup = (s: Shape): MarkupItem => ({
  tagName: s.tagName,
  attrs: { ...s.attrs },
  textContent: s.textContent,
  children: s.children?.map(toMarkup),
})

function markupOf(node: ScreenNode): MarkupItem[] {
  const symbol = symbolOf(node.symbol)!
  const { shapes, scale } = drawNode(symbol, node.props, node.width, node.height)
  return [
    // Everywhere inside the box can be grabbed.
    { tagName: 'rect', attrs: { class: 's-hit', width: node.width, height: node.height } },
    { tagName: 'g', attrs: { class: 'sc-drawing', transform: `scale(${scale[0]} ${scale[1]})` }, children: shapes.map(toMarkup) },
  ]
}

function portsOf(node: ScreenNode) {
  return {
    groups: {
      p: {
        position: 'absolute',
        markup: [{ tagName: 'circle', selector: 'dot' }],
        attrs: { dot: { r: 5, magnet: true, class: 'sc-port' } },
      },
    },
    items: symbolOf(node.symbol)!.ports.map((p) => ({ id: p.id, group: 'p', args: { x: p.x * node.width, y: p.y * node.height } })),
  }
}

const same = (a: Point[], b: Point[]) => a.length === b.length && a.every((p, i) => Math.abs(p.x - b[i]!.x) < 1 && Math.abs(p.y - b[i]!.y) < 1)

export interface CanvasEvents {
  /** The user changed something on the canvas. */
  change: (next: ScreenDocument) => void
  select: (ids: string[]) => void
}

export function createCanvas(container: HTMLElement, events: CanvasEvents) {
  let doc: ScreenDocument
  let syncing = false
  const drawn = new Map<string, string>()

  const locked = (layer: string) => doc?.layers.find((l) => l.id === layer)?.locked ?? false

  const graph: Graph = new Graph({
    container,
    autoResize: true,
    grid: { size: 10, visible: true, type: 'dot' },
    panning: { enabled: true, eventTypes: ['mouseWheelDown', 'rightMouseDown'] },
    mousewheel: { enabled: true, zoomAtMousePosition: true, minScale: 0.15, maxScale: 4 },
    scaling: { min: 0.15, max: 4 },
    interacting: (view) => ({ nodeMovable: !locked(view.cell.getData<{ layer: string }>()?.layer ?? '') }),
    connecting: {
      allowBlank: false,
      allowLoop: false,
      allowNode: false,
      allowEdge: false,
      snap: { radius: 24 },
      connectionPoint: 'anchor',
      anchor: 'center',
      highlight: true,
      createEdge(): Edge {
        return graph.createEdge({ attrs: { line: { class: 's-link-wire', targetMarker: null } } })
      },
    },
  })
  const selection = new Selection({ rubberband: true, multiple: true, movable: true, showNodeSelectionBox: true, showEdgeSelectionBox: false, pointerEvents: 'none' })
  const snapline = new Snapline({ enabled: true })
  graph.use(selection)
  graph.use(snapline)
  const transform = new Transform({
      resizing: { enabled: (n: Node) => !locked(n.getData<{ layer: string }>().layer), minWidth: 16, minHeight: 10 },
      rotating: { enabled: (n: Node) => !locked(n.getData<{ layer: string }>().layer), grid: 15 },
  })
  graph.use(transform)

  /** The node as it is on the canvas right now. */
  function placed(node: ScreenNode): ScreenNode {
    const cell = graph.getCellById(node.id) as Node | null
    if (!cell?.isNode()) return node
    const { x, y } = cell.getPosition()
    const { width, height } = cell.getSize()
    return { ...node, x: Math.round(x), y: Math.round(y), width: Math.round(width), height: Math.round(height), rotation: Math.round(cell.getAngle()) % 360 }
  }

  function autoRoute(link: ScreenLink): Point[] {
    const end = (e: ScreenLink['from']) => {
      const node = doc.nodes.find((n) => n.id === e.node)
      const port = node && symbolOf(node.symbol)?.ports.find((p) => p.id === e.port)
      return node && port ? portPoint(placed(node), port) : null
    }
    const from = end(link.from)
    const to = end(link.to)
    return from && to ? route(from, to, []).slice(1, -1) : []
  }

  function render(next: ScreenDocument): void {
    doc = next
    syncing = true
    const wanted = new Set<string>()
    const nodes = drawingOrder(next)
    const hidden = new Set(next.layers.filter((l) => !l.visible).map((l) => l.id))

    nodes.forEach((node, index) => {
      wanted.add(node.id)
      const sig = JSON.stringify(node)
      let cell = graph.getCellById(node.id) as Node | null
      if (!cell) {
        cell = graph.addNode({ id: node.id, shape: SHAPE, x: node.x, y: node.y, width: node.width, height: node.height, angle: node.rotation, markup: markupOf(node), ports: portsOf(node), data: { layer: node.layer } })
        drawn.set(node.id, sig)
      } else if (drawn.get(node.id) !== sig) {
        cell.setPosition(node.x, node.y)
        cell.resize(node.width, node.height)
        cell.rotate(node.rotation, { absolute: true })
        cell.setMarkup(markupOf(node))
        cell.prop('ports', portsOf(node), { rewrite: true })
        cell.setData({ layer: node.layer }, { overwrite: true })
        drawn.set(node.id, sig)
      }
      cell!.setZIndex(100 + index)
    })

    for (const link of next.links) {
      if (hidden.has(link.layer) || !wanted.has(link.from.node) || !wanted.has(link.to.node)) continue
      wanted.add(link.id)
      const vertices = link.vertices.length ? link.vertices : autoRoute(link)
      let edge = graph.getCellById(link.id) as Edge | null
      if (!edge) {
        edge = graph.addEdge({
          id: link.id,
          source: { cell: link.from.node, port: link.from.port },
          target: { cell: link.to.node, port: link.to.port },
          attrs: { line: { class: `s-link-${link.kind}`, targetMarker: null, stroke: null, strokeWidth: null }, wrap: { strokeWidth: 14 } },
          data: { layer: link.layer },
          zIndex: 1,
        })
      }
      edge!.setVertices(vertices)
    }
    for (const cell of graph.getCells()) {
      if (wanted.has(cell.id)) continue
      graph.removeCell(cell)
      drawn.delete(cell.id)
    }
    syncing = false
  }

  /** Reads what the user did on the canvas back into the document. */
  function collect(): void {
    const nodes = doc.nodes.map((n) => {
      const now = placed(n)
      return JSON.stringify(now) === JSON.stringify(n) ? n : now
    })
    const known = new Set(doc.links.map((l) => l.id))
    const links = doc.links.map((l) => {
      const edge = graph.getCellById(l.id) as Edge | null
      if (!edge) return l
      const source = edge.getSource() as { cell?: string; port?: string }
      const target = edge.getTarget() as { cell?: string; port?: string }
      if (!source.cell || !source.port || !target.cell || !target.port) return l
      const from = { node: source.cell, port: source.port }
      const to = { node: target.cell, port: target.port }
      const moved = { ...l, from, to }
      const corners = edge.getVertices().map((p) => ({ x: Math.round(p.x), y: Math.round(p.y) }))
      const vertices = same(corners, l.vertices.length ? l.vertices : autoRoute(moved)) ? l.vertices : corners
      return JSON.stringify({ ...moved, vertices }) === JSON.stringify(l) ? l : { ...moved, vertices }
    })
    for (const edge of graph.getEdges()) {
      if (known.has(edge.id)) continue
      const source = edge.getSource() as { cell?: string; port?: string }
      const target = edge.getTarget() as { cell?: string; port?: string }
      if (!source.cell || !source.port || !target.cell || !target.port) continue
      const from = doc.nodes.find((n) => n.id === source.cell)!
      const id = newId('l')
      links.push({ id, kind: symbolOf(from.symbol)!.medium, layer: from.layer, from: { node: source.cell, port: source.port }, to: { node: target.cell, port: target.port }, vertices: [], flow: null })
      graph.removeCell(edge)
    }
    const changed = links.length !== doc.links.length || nodes.some((n, i) => n !== doc.nodes[i]) || links.some((l, i) => l !== doc.links[i])
    if (changed) events.change({ ...doc, nodes, links })
  }

  // One place for every gesture: once the pointer is let go, see what moved.
  let frame = 0
  const settle = () => {
    cancelAnimationFrame(frame)
    frame = requestAnimationFrame(collect)
  }
  window.addEventListener('pointerup', settle)
  window.addEventListener('mouseup', settle)

  graph.on('node:change:position', ({ node }: { node: Node }) => {
    if (syncing) return
    for (const l of doc.links) {
      if (l.vertices.length || (l.from.node !== node.id && l.to.node !== node.id)) continue
      ;(graph.getCellById(l.id) as Edge | null)?.setVertices(autoRoute(l))
    }
  })

  let reselecting = false
  graph.on('selection:changed', () => {
    if (reselecting) return
    const ids = selection.getSelectedCells().map((c) => c.id)
    const whole = withGroups(doc, ids)
    if (whole.length > ids.length) {
      reselecting = true
      selection.reset(whole)
      reselecting = false
    }
    for (const edge of graph.getEdges()) {
      const on = whole.includes(edge.id)
      edge.attr('line/class', `s-link-${doc.links.find((l) => l.id === edge.id)?.kind ?? 'wire'}${on ? ' is-selected' : ''}`)
      if (on) edge.addTools([{ name: 'vertices' }])
      else edge.removeTools()
    }
    showHandles(whole)
    events.select(whole)
  })

  /** Resize and rotate handles whenever exactly one symbol is selected, however that happened. */
  function showHandles(ids: string[]): void {
    transform.clearWidgets()
    const only = ids.length === 1 ? (graph.getCellById(ids[0]!) as Node | null) : null
    if (only?.isNode() && !locked(only.getData<{ layer: string }>().layer)) transform.createWidget(only)
  }

  return {
    render,
    select: (ids: string[]) => selection.reset(ids.filter((id) => graph.getCellById(id))),
    toLocal: (clientX: number, clientY: number): Point => graph.clientToLocal(clientX, clientY),
    centre(): Point {
      const box = container.getBoundingClientRect()
      return graph.clientToLocal(box.left + box.width / 2, box.top + box.height / 2)
    },
    zoom: (factor: number) => graph.zoom(factor > 1 ? graph.zoom() * (factor - 1) : -graph.zoom() * (1 - factor)),
    fit(): void {
      const scale = Math.min(1.5, (container.clientWidth - 40) / doc.width, (container.clientHeight - 40) / doc.height)
      graph.zoomTo(Math.max(0.15, scale))
      graph.translate((container.clientWidth - doc.width * scale) / 2, (container.clientHeight - doc.height * scale) / 2)
    },
    pan: (dx: number, dy: number) => graph.translateBy(dx, dy),
    setSnap(on: boolean): void {
      graph.setGridSize(on ? 10 : 1)
      if (on) snapline.enable()
      else snapline.disable()
    },
    /** Keeps the outline of the page in step with pan and zoom. */
    onView(listener: (scale: number, x: number, y: number) => void): void {
      const tell = () => {
        const { tx, ty } = graph.translate()
        listener(graph.zoom(), tx, ty)
      }
      graph.on('scale', tell)
      graph.on('translate', tell)
    },
    dispose(): void {
      cancelAnimationFrame(frame)
      window.removeEventListener('pointerup', settle)
      window.removeEventListener('mouseup', settle)
      graph.dispose()
    },
  }
}

export type Canvas = ReturnType<typeof createCanvas>
