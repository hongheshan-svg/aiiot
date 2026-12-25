<script setup lang="ts">
// Fits a fixed-size screen into whatever it is given; wheel and pinch zoom,
// drag pans.
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = defineProps<{
  width: number
  height: number
  /** On a narrow window, do not shrink below this; pan instead. */
  readable?: number
  fixed?: boolean
}>()

const el = ref<HTMLDivElement>()
const scale = ref(1)
const x = ref(0)
const y = ref(0)
let touched = false

const fitScale = () => Math.min(el.value!.clientWidth / props.width, el.value!.clientHeight / props.height)

function fit(whole = false): void {
  if (!el.value) return
  touched = false
  const narrow = el.value.clientWidth < 700
  scale.value = Math.max(fitScale(), !whole && narrow ? (props.readable ?? 0) : 0)
  x.value = Math.max(0, (el.value.clientWidth - props.width * scale.value) / 2)
  y.value = Math.max(0, (el.value.clientHeight - props.height * scale.value) / 2)
}

function zoomAt(factor: number, px: number, py: number): void {
  const next = Math.min(4, Math.max(Math.min(fitScale(), 0.2), scale.value * factor))
  x.value = px - ((px - x.value) * next) / scale.value
  y.value = py - ((py - y.value) * next) / scale.value
  scale.value = next
  touched = true
}
const zoomBy = (factor: number) => zoomAt(factor, el.value!.clientWidth / 2, el.value!.clientHeight / 2)

const pointers = new Map<number, { x: number; y: number }>()
let moved = 0

const local = (e: PointerEvent | WheelEvent) => {
  const box = el.value!.getBoundingClientRect()
  return { x: e.clientX - box.left, y: e.clientY - box.top }
}

function down(e: PointerEvent): void {
  if (props.fixed) return
  if (!pointers.size) moved = 0
  pointers.set(e.pointerId, local(e))
}

function move(e: PointerEvent): void {
  const last = pointers.get(e.pointerId)
  if (!last) return
  const now = local(e)
  const other = [...pointers].find(([id]) => id !== e.pointerId)?.[1]
  if (other) {
    const before = Math.hypot(last.x - other.x, last.y - other.y)
    const after = Math.hypot(now.x - other.x, now.y - other.y)
    if (before > 0) zoomAt(after / before, (now.x + other.x) / 2, (now.y + other.y) / 2)
    moved += 10
  } else {
    moved += Math.abs(now.x - last.x) + Math.abs(now.y - last.y)
    // Captured only once it is a drag, so that a tap still reaches its symbol.
    if (moved > 6) {
      if (!el.value!.hasPointerCapture(e.pointerId)) el.value!.setPointerCapture(e.pointerId)
      x.value += now.x - last.x
      y.value += now.y - last.y
      touched = true
    }
  }
  pointers.set(e.pointerId, now)
}

const up = (e: PointerEvent) => pointers.delete(e.pointerId)

function wheel(e: WheelEvent): void {
  if (props.fixed) return
  e.preventDefault()
  const at = local(e)
  zoomAt(Math.exp(-e.deltaY * 0.0015), at.x, at.y)
}

/** A drag that ends on a symbol is not a click on it. */
function click(e: MouseEvent): void {
  if (moved > 6) e.stopPropagation()
}

let observer: ResizeObserver | undefined
onMounted(() => {
  observer = new ResizeObserver(() => !touched && fit())
  observer.observe(el.value!)
  fit()
})
onBeforeUnmount(() => observer?.disconnect())
watch(() => [props.width, props.height], () => fit())
defineExpose({ fit, zoomBy })
</script>

<template>
  <div
    ref="el"
    class="pan-zoom"
    :class="{ fixed }"
    @pointerdown="down"
    @pointermove="move"
    @pointerup="up"
    @pointercancel="up"
    @wheel="wheel"
    @click.capture="click"
  >
    <div class="content" :style="{ transform: `translate(${x}px, ${y}px) scale(${scale})`, width: `${width}px`, height: `${height}px` }">
      <slot />
    </div>
  </div>
</template>

<style scoped>
.pan-zoom {
  position: relative;
  width: 100%;
  height: 100%;
  overflow: hidden;
  touch-action: none;
  cursor: grab;
}
.pan-zoom.fixed {
  cursor: default;
}
.content {
  position: absolute;
  top: 0;
  left: 0;
  transform-origin: 0 0;
}
</style>
