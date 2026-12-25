<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { api } from '@/api'
import AppIcon from '@/components/AppIcon.vue'
import { act, confirmDanger } from '@/lib/actions'
import { linePath } from '@/lib/paths'
import { useSession } from '@/stores/session'
import { createCanvas, type Canvas } from '../editor/canvas'
import DataPanel from '../editor/DataPanel.vue'
import LayerPanel from '../editor/LayerPanel.vue'
import Palette from '../editor/Palette.vue'
import PropertyPanel from '../editor/PropertyPanel.vue'
import ScreenPanel from '../editor/ScreenPanel.vue'
import { align, copy, createNode, group, History, paste, remove, restack, ungroup, updateNodes, type Alignment, type Clipping, type Restack } from '../model/document'
import type { ScadaContext } from '../model/service'
import type { Screen, ScreenDocument } from '../model/types'
import { symbolOf } from '../symbols/library'
import '../symbols/symbols.css'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()
const id = String(route.params.id)
const line = session.lines.find((l) => l.id === route.params.line)!
const back = linePath(line.id, 'screens')

const screen = shallowRef<Screen>()
const context = shallowRef<ScadaContext>({ products: [], sites: [] })
const doc = shallowRef<ScreenDocument>()
const name = ref('')
const selected = ref<string[]>([])
const snap = ref(true)
const leftTab = ref('palette')
const rightTab = ref('properties')
const view = ref({ scale: 1, x: 0, y: 0 })
const steps = ref(0)
let history: History
let canvas: Canvas | undefined
let clipboard: Clipping | null = null
const saved = ref('')

const host = ref<HTMLDivElement>()
const snapshot = () => JSON.stringify([name.value, doc.value])
const unsaved = computed(() => !!doc.value && JSON.stringify([name.value, doc.value]) !== saved.value)
const canUndo = computed(() => steps.value >= 0 && !!history?.canUndo)
const canRedo = computed(() => steps.value >= 0 && !!history?.canRedo)
const node = computed(() => {
  const found = doc.value?.nodes.filter((n) => selected.value.includes(n.id)) ?? []
  return found.length === 1 ? found[0]! : null
})
const nodeCount = computed(() => doc.value?.nodes.filter((n) => selected.value.includes(n.id)).length ?? 0)

function show(next: ScreenDocument, select?: string[]): void {
  const keep = select ?? selected.value
  doc.value = next
  steps.value++
  canvas!.render(next)
  if (select) canvas!.select(keep)
  selected.value = keep.filter((x) => next.nodes.some((n) => n.id === x) || next.links.some((l) => l.id === x))
}
function commit(next: ScreenDocument, select?: string[]): void {
  if (history.commit(next)) show(history.present, select)
  else if (select) canvas!.select(select)
}

const layer = () => doc.value!.layers.filter((l) => l.visible && !l.locked).at(-1)?.id ?? doc.value!.layers[0]!.id
function add(symbolId: string, at?: { x: number; y: number }): void {
  const symbol = symbolOf(symbolId)!
  const centre = at ?? canvas!.centre()
  const grid = snap.value ? 10 : 1
  const place = { x: Math.round((centre.x - symbol.width / 2) / grid) * grid, y: Math.round((centre.y - symbol.height / 2) / grid) * grid }
  const made = createNode(symbol, place, layer())
  commit({ ...doc.value!, nodes: [...doc.value!.nodes, made] }, [made.id])
}
function drop(e: DragEvent): void {
  const symbol = e.dataTransfer?.getData('application/x-aiiot-symbol')
  if (symbol && symbolOf(symbol)) add(symbol, canvas!.toLocal(e.clientX, e.clientY))
}

const undo = () => show(history.undo())
const redo = () => show(history.redo())
const doCopy = () => {
  if (nodeCount.value) clipboard = copy(doc.value!, selected.value)
}
let pasted = 0
function doPaste(): void {
  if (!clipboard) return
  const result = paste(doc.value!, clipboard, 20 * ++pasted, layer())
  commit(result.document, result.ids)
}
const doRemove = () => commit(remove(doc.value!, selected.value), [])
const doGroup = () => commit(group(doc.value!, selected.value))
const doUngroup = () => commit(ungroup(doc.value!, selected.value))
const doAlign = (how: Alignment) => commit(align(doc.value!, selected.value, how))
const doRestack = (how: Restack) => commit(restack(doc.value!, selected.value, how))

async function save(quiet = false): Promise<boolean> {
  return act(async () => {
    screen.value = await api.scada.saveDraft(id, name.value, doc.value!)
    name.value = screen.value.name
    saved.value = snapshot()
  }, quiet ? undefined : t('scada.editor.saved'))
}
async function publish(): Promise<void> {
  const next = (screen.value!.versions.at(-1)?.number ?? 0) + 1
  if (!(await confirmDanger(t('scada.editor.publishConfirm', { n: next }), t('scada.editor.publish')))) return
  if (!(await save(true))) return
  await act(async () => (screen.value = await api.scada.publish(id)), t('scada.editor.publishedAs', { n: next }))
}
async function preview(): Promise<void> {
  if (await save(true)) await router.push({ path: `/screens/${line.id}/${id}/run`, query: { version: 'draft' } })
}
async function assign(site: string, role: string, device: string | null): Promise<void> {
  await act(async () => (screen.value = { ...(await api.scada.assign(id, site, role, device)), draft: doc.value! }))
}

const typing = (target: EventTarget | null) => target instanceof HTMLElement && !!target.closest('input, textarea, .el-select, .el-message-box, .el-dialog, button')
const space = ref(false)
function keydown(e: KeyboardEvent): void {
  if (!doc.value || (typing(e.target) && !((e.ctrlKey || e.metaKey) && e.key === 's'))) return
  const command = e.ctrlKey || e.metaKey
  const key = e.key.toLowerCase()
  const run = (action: () => void) => {
    e.preventDefault()
    action()
  }
  if (key === ' ') return run(() => (space.value = true))
  if (command && key === 's') return run(() => void save())
  if (command && key === 'z') return run(e.shiftKey ? redo : undo)
  if (command && key === 'y') return run(redo)
  if (command && key === 'c') return run(doCopy)
  if (command && key === 'v') return run(doPaste)
  if (command && key === 'd') return run(() => (doCopy(), doPaste()))
  if (command && key === 'g') return run(e.shiftKey ? doUngroup : doGroup)
  if (command && key === 'a') return run(() => canvas!.select(doc.value!.nodes.map((n) => n.id)))
  if (key === 'delete' || key === 'backspace') return run(doRemove)
  if (key === 'escape') return run(() => canvas!.select([]))
  const nudge: Record<string, [number, number]> = { arrowleft: [-1, 0], arrowright: [1, 0], arrowup: [0, -1], arrowdown: [0, 1] }
  const by = nudge[key]
  if (by && nodeCount.value) {
    const step = e.shiftKey ? 10 : 1
    run(() => commit(updateNodes(doc.value!, selected.value, (n) => ({ x: n.x + by[0] * step, y: n.y + by[1] * step }))))
  }
}
const keyup = (e: KeyboardEvent) => e.key === ' ' && (space.value = false)

let dragging: { x: number; y: number } | null = null
function panStart(e: PointerEvent): void {
  dragging = { x: e.clientX, y: e.clientY }
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
}
function panMove(e: PointerEvent): void {
  if (!dragging) return
  canvas!.pan(e.clientX - dragging.x, e.clientY - dragging.y)
  dragging = { x: e.clientX, y: e.clientY }
}

watch(snap, (on) => canvas?.setSnap(on))
const unload = (e: BeforeUnloadEvent) => unsaved.value && e.preventDefault()

onMounted(async () => {
  window.addEventListener('keydown', keydown)
  window.addEventListener('keyup', keyup)
  window.addEventListener('beforeunload', unload)
  const ok = await act(async () => {
    if ((await api.scada.conditions()).permission === 'view') {
      ElMessage.warning(t('scada.list.viewOnly'))
      return void router.replace(back)
    }
    const [found, known] = await Promise.all([api.scada.get(id), api.scada.context(line.categories)])
    if (!host.value) return
    screen.value = found
    context.value = known
    name.value = found.name
    history = new History(found.draft)
    canvas = createCanvas(host.value, { change: (next) => commit(next), select: (ids) => (selected.value = ids) })
    canvas.onView((scale, x, y) => (view.value = { scale, x, y }))
    show(found.draft, [])
    saved.value = snapshot()
    canvas.fit()
  })
  if (!ok) await router.replace(back)
})
onBeforeUnmount(() => {
  window.removeEventListener('keydown', keydown)
  window.removeEventListener('keyup', keyup)
  window.removeEventListener('beforeunload', unload)
  canvas?.dispose()
})
onBeforeRouteLeave(async () => !unsaved.value || (await confirmDanger(t('scada.editor.leave'), t('common.confirm'))))

const alignments: Alignment[] = ['left', 'center', 'right', 'top', 'middle', 'bottom', 'across', 'down']
const restacks: Restack[] = ['front', 'forward', 'backward', 'back']
</script>

<template>
  <div class="editor">
    <header class="bar">
      <el-button text circle :aria-label="t('scada.editor.back')" :title="t('scada.editor.back')" @click="router.push(back)"><AppIcon name="back" /></el-button>
      <el-input v-model="name" class="name" maxlength="60" :aria-label="t('scada.list.name')" />
      <el-tag v-if="screen?.versions.length" type="success" disable-transitions>{{ t('scada.list.published', { n: screen.versions.at(-1)!.number }) }}</el-tag>
      <el-tag v-if="unsaved" type="warning" disable-transitions>{{ t('scada.editor.dirty') }}</el-tag>
      <el-button-group>
        <el-button size="small" :disabled="!canUndo" data-tool="undo" @click="undo">{{ t('scada.editor.undo') }}</el-button>
        <el-button size="small" :disabled="!canRedo" data-tool="redo" @click="redo">{{ t('scada.editor.redo') }}</el-button>
      </el-button-group>
      <el-button-group>
        <el-button size="small" :disabled="!nodeCount" data-tool="copy" @click="doCopy">{{ t('scada.editor.copy') }}</el-button>
        <el-button size="small" data-tool="paste" @click="doPaste">{{ t('scada.editor.paste') }}</el-button>
        <el-button size="small" :disabled="!selected.length" data-tool="delete" @click="doRemove">{{ t('scada.editor.remove') }}</el-button>
      </el-button-group>
      <el-button-group>
        <el-button size="small" :disabled="nodeCount < 2" data-tool="group" @click="doGroup">{{ t('scada.editor.group') }}</el-button>
        <el-button size="small" :disabled="!nodeCount" @click="doUngroup">{{ t('scada.editor.ungroup') }}</el-button>
      </el-button-group>
      <el-dropdown trigger="click" :disabled="nodeCount < 2" @command="doAlign">
        <el-button size="small" :disabled="nodeCount < 2" data-tool="align">{{ t('scada.editor.align') }}</el-button>
        <template #dropdown>
          <el-dropdown-menu><el-dropdown-item v-for="a in alignments" :key="a" :command="a">{{ t(`scada.editor.alignTo.${a}`) }}</el-dropdown-item></el-dropdown-menu>
        </template>
      </el-dropdown>
      <el-dropdown trigger="click" :disabled="!nodeCount" @command="doRestack">
        <el-button size="small" :disabled="!nodeCount">{{ t('scada.editor.order') }}</el-button>
        <template #dropdown>
          <el-dropdown-menu><el-dropdown-item v-for="o in restacks" :key="o" :command="o">{{ t(`scada.editor.orderTo.${o}`) }}</el-dropdown-item></el-dropdown-menu>
        </template>
      </el-dropdown>
      <el-button-group>
        <el-button size="small" :aria-label="t('scada.editor.zoomOut')" :title="t('scada.editor.zoomOut')" @click="canvas?.zoom(0.8)">−</el-button>
        <el-button size="small" data-tool="fit" :title="t('scada.editor.fit')" @click="canvas?.fit()">{{ Math.round(view.scale * 100) }}%</el-button>
        <el-button size="small" :aria-label="t('scada.editor.zoomIn')" :title="t('scada.editor.zoomIn')" @click="canvas?.zoom(1.25)">+</el-button>
      </el-button-group>
      <el-checkbox v-model="snap">{{ t('scada.editor.snap') }}</el-checkbox>
      <span class="spacer" />
      <el-button data-tool="save" :disabled="!unsaved" @click="save()">{{ t('scada.editor.save') }}</el-button>
      <el-button data-tool="preview" @click="preview">{{ t('scada.editor.preview') }}</el-button>
      <el-button type="primary" data-tool="publish" :disabled="!screen" @click="publish">{{ t('scada.editor.publish') }}</el-button>
    </header>
    <div class="body">
      <aside class="left">
        <el-tabs v-model="leftTab" stretch>
          <el-tab-pane name="palette" :label="t('scada.editor.palette')"><Palette @add="add($event)" /></el-tab-pane>
          <el-tab-pane name="layers" :label="t('scada.editor.layers')"><LayerPanel v-if="doc" :document="doc" @change="commit($event)" /></el-tab-pane>
        </el-tabs>
      </aside>
      <main @dragover.prevent @drop.prevent="drop" @contextmenu.prevent>
        <!-- The page the screen will be, under the cells. -->
        <div v-if="doc" class="page" :style="{ left: `${view.x}px`, top: `${view.y}px`, width: `${doc.width * view.scale}px`, height: `${doc.height * view.scale}px` }" />
        <div class="host"><div ref="host" class="scada canvas" /></div>
        <div v-if="space" class="hand" @pointerdown="panStart" @pointermove="panMove" @pointerup="dragging = null" />
        <p class="hint tiny muted">{{ t('scada.editor.hint') }}</p>
      </main>
      <aside class="right">
        <el-tabs v-model="rightTab" stretch>
          <el-tab-pane name="properties" :label="t('scada.editor.properties')">
            <PropertyPanel v-if="doc" :key="selected.join()" :document="doc" :selected="selected" :products="context.products" @change="commit($event)" />
          </el-tab-pane>
          <el-tab-pane name="data" :label="t('scada.editor.data')">
            <DataPanel v-if="doc && node" :key="node.id" :document="doc" :node="node" :products="context.products" @change="commit($event)" />
            <p v-else class="muted">{{ t('scada.editor.nothing') }}</p>
          </el-tab-pane>
          <el-tab-pane name="screen" :label="t('scada.editor.screen')">
            <ScreenPanel v-if="doc && screen" :document="doc" :screen="screen" :products="context.products" :sites="context.sites" @change="commit($event)" @assign="assign" />
          </el-tab-pane>
        </el-tabs>
      </aside>
    </div>
  </div>
</template>

<style scoped>
.editor {
  display: flex;
  flex-direction: column;
  height: 100vh;
  height: 100dvh;
}
.bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s-xs);
  padding: var(--s-xs) var(--s-m);
  background: var(--c-surface);
  border-bottom: 1px solid var(--c-hairline);
}
.bar .el-button + .el-button {
  margin-left: 0;
}
.name {
  width: 180px;
}
.body {
  display: flex;
  flex: 1;
  min-height: 0;
}
aside {
  flex: none;
  overflow-y: auto;
  padding: 0 var(--s-s) var(--s-l);
  background: var(--c-surface);
}
.left {
  width: 210px;
  border-right: 1px solid var(--c-hairline);
}
.right {
  width: 270px;
  border-left: 1px solid var(--c-hairline);
}
main {
  position: relative;
  flex: 1;
  min-width: 0;
  overflow: hidden;
  background: var(--c-page);
}
.page {
  position: absolute;
  background: var(--c-surface);
  box-shadow: var(--shadow-round);
  border: 1px solid var(--c-hairline);
  pointer-events: none;
}
.host,
.hand {
  position: absolute;
  inset: 0;
}
.hand {
  cursor: grab;
  touch-action: none;
}
.canvas {
  width: 100%;
  height: 100%;
}
.hint {
  position: absolute;
  left: var(--s-s);
  bottom: var(--s-xxs);
  margin: 0;
  pointer-events: none;
}
/* Ports show while the pointer is over their symbol. */
.canvas :deep(.sc-port) {
  fill: var(--c-surface);
  stroke: var(--c-primary);
  stroke-width: 1.5;
  opacity: 0;
  cursor: crosshair;
}
.canvas :deep(.x6-node:hover .sc-port),
.canvas :deep(.x6-port-body.available),
.canvas :deep(.available-magnet) {
  opacity: 1;
}
.canvas :deep(.x6-edge path.is-selected) {
  stroke: var(--c-primary);
}
.canvas :deep(.x6-widget-selection-box) {
  border: 1px dashed var(--c-primary);
}
.canvas :deep(.x6-graph-svg) {
  overflow: visible;
}
</style>
