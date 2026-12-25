<script setup lang="ts">
import { computed } from 'vue'
import { useFormat } from '@/lib/format'

const props = defineProps<{ value: number | null; min: number; max: number; unit?: string; label: string }>()
const fmt = useFormat()
/** Length of the half circle of radius 50. */
const length = Math.PI * 50
const share = computed(() =>
  props.value === null ? 0 : Math.min(1, Math.max(0, (props.value - props.min) / (props.max - props.min || 1))),
)
const text = computed(() => (props.value === null ? '—' : fmt.number(props.value)))
</script>

<template>
  <figure class="gauge">
    <svg viewBox="0 0 120 70" role="img" :aria-label="`${label}: ${text} ${unit ?? ''}`">
      <path class="track" d="M10 62 A50 50 0 0 1 110 62" />
      <path v-if="value !== null" class="fill" d="M10 62 A50 50 0 0 1 110 62" :stroke-dasharray="`${share * length} ${length}`" />
      <text x="60" y="55" class="value">{{ text }}</text>
      <text x="60" y="68" class="unit">{{ unit }}</text>
    </svg>
    <span class="range tiny muted num"><span>{{ fmt.number(min) }}</span><span>{{ fmt.number(max) }}</span></span>
    <figcaption class="small muted">{{ label }}</figcaption>
  </figure>
</template>

<style scoped>
.gauge {
  width: 150px;
  margin: 0;
  text-align: center;
}
svg {
  display: block;
  width: 100%;
}
path {
  fill: none;
  stroke-width: 9;
  stroke-linecap: round;
}
.track {
  stroke: var(--c-round-off);
}
.fill {
  stroke: var(--c-primary);
}
text {
  text-anchor: middle;
  fill: var(--c-ink);
}
.value {
  font-size: 19px;
  font-weight: 700;
}
.unit {
  font-size: 10px;
  fill: var(--c-secondary);
}
.range {
  display: flex;
  justify-content: space-between;
  padding: 0 4px;
}
</style>
