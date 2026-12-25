<script setup lang="ts">
// Draws a screen document with live values. It is the runtime, the thumbnail and
// the probe's subject; it does not load the editing canvas.
import { computed, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import { drawingOrder, linkPoints } from '../model/document'
import { nodeState, read, type NodeState } from '../model/binding'
import type { LiveFrame, ScadaProduct, ScreenDocument, ScreenLink, ScreenNode } from '../model/types'
import { symbolOf } from '../symbols/library'
import SymbolNode from './SymbolNode'
import '../symbols/symbols.css'

const AlarmWidget = defineAsyncComponent(() => import('./AlarmWidget.vue'))
const TrendWidget = defineAsyncComponent(() => import('./TrendWidget.vue'))

const props = defineProps<{
  document: ScreenDocument
  frame?: LiveFrame | null
  /** Role id to device id. */
  devices?: Record<string, string>
  products?: ScadaProduct[]
  controllable?: boolean
  /** A still picture: no animation, no HTML widgets. */
  still?: boolean
}>()
const emit = defineEmits<{ activate: [node: ScreenNode] }>()
const { t } = useI18n()

const words = computed(() =>
  Object.fromEntries(['offline', 'unbound', 'stale', 'bad', 'uncertain', 'warning', 'critical'].map((k) => [k, t(`scada.badge.${k}`)])),
)
const nodes = computed(() => drawingOrder(props.document))
const visible = computed(() => new Set(props.document.layers.filter((l) => l.visible).map((l) => l.id)))
const links = computed(() =>
  props.document.links
    .filter((l) => visible.value.has(l.layer))
    .flatMap((l) => {
      const points = linkPoints(props.document, l, symbolOf)
      return points ? [{ link: l, d: `M ${points.map((p) => `${p.x} ${p.y}`).join(' L ')}` }] : []
    }),
)

// The same object is handed down while nothing a node shows has changed.
const cache = new Map<string, { sig: string; state: NodeState }>()
const states = computed(() => {
  const frame = props.frame
  const found = new Map<string, NodeState>()
  if (!frame) return found
  for (const node of nodes.value) {
    const state = nodeState(node, props.devices ?? {}, frame)
    const sig = `${state.quality}|${state.offline}|${state.alarm}|${Object.values(state.inputs).map((r) => `${String(r.value)}:${r.quality}`).join(';')}`
    const last = cache.get(node.id)
    if (last?.sig === sig) found.set(node.id, last.state)
    else {
      cache.set(node.id, { sig, state })
      found.set(node.id, state)
    }
  }
  return found
})

function flows(link: ScreenLink): boolean {
  if (!link.flow || !props.frame) return false
  const { value, quality } = read(link.flow, props.devices ?? {}, props.frame)
  return quality !== 'bad' && quality !== 'stale' && Number(value) > 0
}
const widgets = computed(() => (props.still ? [] : nodes.value.filter((n) => symbolOf(n.symbol)?.widget)))
const box = (n: ScreenNode) => ({ left: `${n.x}px`, top: `${n.y}px`, width: `${n.width}px`, height: `${n.height}px` })
</script>

<template>
  <div class="scada screen" :class="{ 'no-motion': still }" :style="{ width: `${document.width}px`, height: `${document.height}px` }">
    <svg :width="document.width" :height="document.height" :viewBox="`0 0 ${document.width} ${document.height}`">
      <template v-for="{ link, d } in links" :key="link.id">
        <path :d="d" :class="[`s-link-${link.kind}`, link.kind === 'wire' && flows(link) && 'is-live']" :data-link="link.id" />
        <path v-if="link.kind === 'pipe' && flows(link)" :d="d" class="s-link-flow" />
      </template>
      <SymbolNode
        v-for="node in nodes"
        :key="node.id"
        :node="node"
        :state="states.get(node.id) ?? null"
        :words="words"
        :controllable="controllable"
        @activate="emit('activate', $event)"
      />
    </svg>
    <div v-for="node in widgets" :key="node.id" class="widget" :style="box(node)">
      <AlarmWidget v-if="symbolOf(node.symbol)!.widget === 'alarms'" :node="node" :alarms="frame?.alarms ?? []" />
      <TrendWidget v-else :node="node" :frame="frame ?? null" :devices="devices ?? {}" :products="products ?? []" :roles="document.roles" />
    </div>
  </div>
</template>

<style scoped>
.screen {
  position: relative;
  background: var(--sc-bg);
}
svg {
  display: block;
  overflow: visible;
}
.widget {
  position: absolute;
}
:deep(.sc-node.is-control) {
  cursor: pointer;
  outline: none;
}
:deep(.sc-target) {
  fill: transparent;
  stroke: transparent;
  stroke-width: 1.5;
}
:deep(.is-control:hover .sc-target),
:deep(.is-control:focus-visible .sc-target) {
  stroke: var(--c-primary);
  fill: var(--c-primary-tint);
  fill-opacity: 0.35;
}
</style>
