<script setup lang="ts">
import type { EChartsCoreOption } from 'echarts/core'
import { computed } from 'vue'
import ChartBox from '@/components/ChartBox.vue'
import type { LiveFrame, RoleDef, ScadaProduct, ScreenNode } from '../model/types'

const props = defineProps<{
  node: ScreenNode
  frame: LiveFrame | null
  devices: Record<string, string>
  products: ScadaProduct[]
  roles: RoleDef[]
}>()

// Series are told apart by what differs: the role, or else the property.
const series = computed(() => {
  const bindings = Object.values(props.node.inputs)
  const oneProperty = new Set(bindings.map((b) => b.property)).size === 1
  return bindings.map((b) => {
    const role = props.roles.find((r) => r.id === b.role)
    const property = props.products.find((p) => p.key === role?.product)?.properties.find((p) => p.id === b.property)
    const name = (oneProperty ? role?.label : property?.name) ?? b.property
    return {
      name: property?.unit ? `${name} (${property.unit})` : name,
      data: props.frame?.history[`${props.devices[b.role]}.${b.property}`] ?? [],
    }
  })
})

const option = computed(() => {
  const list = series.value
  // A short chart has room for few gridlines.
  const splitNumber = props.node.height < 180 ? 2 : 5
  const bar = props.node.props.style === 'bar'
  const length = Math.max(0, ...list.map((s) => s.data.length))
  return (): EChartsCoreOption => ({
    animation: false,
    // The title says what a single series is.
    legend: list.length > 1 ? {} : undefined,
    grid: list.length > 1 ? {} : { top: 12 },
    tooltip: { trigger: 'axis' },
    xAxis: { type: 'category', data: Array.from({ length }, (_, i) => `${i - length + 1}s`) },
    yAxis: { type: 'value', scale: !bar, splitNumber },
    series: list.map((s) => ({ name: s.name, type: bar ? 'bar' : 'line', showSymbol: false, data: s.data })),
  })
})
</script>

<template>
  <section class="trend">
    <h3 class="ellipsis">{{ node.props.title }}</h3>
    <ChartBox :option="option" :height="Math.max(60, node.height - 46)" :label="String(node.props.title)" />
  </section>
</template>

<style scoped>
.trend {
  height: 100%;
  overflow: hidden;
  padding: 10px 14px 4px;
  background: var(--c-surface);
  border: 1px solid var(--c-hairline);
  border-radius: 12px;
}
</style>
