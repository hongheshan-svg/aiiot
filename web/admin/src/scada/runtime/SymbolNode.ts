// One symbol on a running screen. A render function: it is re-run only when its
// own node or state changes, which is what keeps large screens affordable.
import { defineComponent, h, type PropType } from 'vue'
import { applyRules } from '../model/appearance'
import type { NodeState } from '../model/binding'
import type { ScreenNode } from '../model/types'
import { drawNode, symbolOf } from '../symbols/library'
import { renderShapes } from './shapes'

export default defineComponent({
  props: {
    node: { type: Object as PropType<ScreenNode>, required: true },
    state: { type: Object as PropType<NodeState | null>, default: null },
    /** Badge texts by kind, already in the console's language. */
    words: { type: Object as PropType<Record<string, string>>, required: true },
    controllable: Boolean,
  },
  emits: ['activate'],
  setup(props, { emit }) {
    return () => {
      const { node, state } = props
      const symbol = symbolOf(node.symbol)
      if (!symbol) return null
      const drawing = drawNode(symbol, node.props, node.width, node.height)
      const [sx, sy] = drawing.scale
      const shapes = applyRules(symbol, drawing.shapes, node.props, state)
      const { width, height } = node
      const classes = ['sc-node']
      const badges: { kind: string; alarm: boolean }[] = []
      let outline: string | null = null
      // A chart shows several sources and flags none of them as a whole.
      if (state && !symbol.widget) {
        if (state.offline) {
          classes.push('q-offline')
          badges.push({ kind: 'offline', alarm: false })
        } else if (state.quality === 'unbound') {
          classes.push('q-unbound')
          badges.push({ kind: 'unbound', alarm: false })
        } else if (state.quality === 'stale' || state.quality === 'bad' || state.quality === 'uncertain') {
          classes.push(`q-${state.quality}`)
          outline = state.quality
          badges.push({ kind: state.quality, alarm: false })
        }
        if (state.alarm) {
          outline = state.alarm
          badges.push({ kind: state.alarm, alarm: true })
        }
      }
      const interactive = props.controllable && Object.keys(node.actions).length > 0
      return h(
        'g',
        {
          class: [...classes, interactive && 'is-control'],
          transform: `translate(${node.x} ${node.y}) rotate(${node.rotation} ${width / 2} ${height / 2})`,
          ...(interactive
            ? {
                role: 'button',
                tabindex: 0,
                'data-node': node.id,
                'aria-label': String(node.props.label || node.symbol),
                onClick: () => emit('activate', node),
                onKeydown: (e: KeyboardEvent) => (e.key === 'Enter' || e.key === ' ') && (e.preventDefault(), emit('activate', node)),
              }
            : { 'data-node': node.id }),
        },
        [
          interactive ? h('rect', { class: 'sc-target', x: -8, y: -8, width: width + 16, height: height + 16, rx: 8 }) : null,
          h('g', { class: 'sc-drawing', transform: sx !== 1 || sy !== 1 ? `scale(${sx} ${sy})` : undefined }, renderShapes(shapes)),
          outline ? h('rect', { class: `sc-outline o-${outline}`, x: -5, y: -5, width: width + 10, height: height + 10, rx: 8 }) : null,
          ...badges.map((b, i) => {
            const label = props.words[b.kind] ?? b.kind
            const size = [...label].reduce((w, c) => w + (c.charCodeAt(0) > 255 ? 11 : 6.5), 12)
            return h('g', { class: ['sc-badge', b.alarm && 'b-alarm'], transform: `translate(${width + 6 - size} ${-12 - i * 18})` }, [
              h('rect', { width: size, height: 17, rx: 8 }),
              h('text', { x: size / 2, y: 12.5, 'text-anchor': 'middle' }, label),
            ])
          }),
        ],
      )
    }
  },
})
