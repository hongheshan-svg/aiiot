<script setup lang="ts">
import { BarChart, LineChart, ScatterChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { init, use, type ECharts, type EChartsCoreOption } from 'echarts/core'
import { CanvasRenderer } from 'echarts/renderers'
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { brandColors, isDark } from '@/theme/useTheme'

use([BarChart, LineChart, ScatterChart, GridComponent, LegendComponent, TooltipComponent, CanvasRenderer])

export interface ChartTheme {
  /** Series colours in their fixed order. */
  series: string[]
  warning: string
  text: string
  surface: string
}

const props = defineProps<{ option: (theme: ChartTheme) => EChartsCoreOption; height?: number; label: string }>()
const el = ref<HTMLDivElement>()
let chart: ECharts | undefined
let observer: ResizeObserver | undefined

function render(): void {
  if (!chart) return
  const css = getComputedStyle(document.documentElement)
  const v = (name: string) => css.getPropertyValue(name).trim()
  const theme: ChartTheme = {
    series: [1, 2, 3, 4].map((n) => v(`--chart-${n}`)),
    warning: v('--c-warning'),
    text: v('--c-regular'),
    surface: v('--c-surface'),
  }
  const axis = {
    axisLine: { lineStyle: { color: v('--c-hairline') } },
    axisTick: { show: false },
    axisLabel: { color: v('--c-secondary') },
    splitLine: { lineStyle: { color: v('--c-hairline') } },
  }
  const option = props.option(theme) as Record<string, unknown>
  // The axis name carries the unit, so it must stay readable in both themes.
  const styled = (given: unknown) => {
    const own = given as { nameTextStyle?: object }
    return { ...axis, ...own, nameTextStyle: { color: v('--c-secondary'), ...own.nameTextStyle } }
  }
  chart.setOption(
    {
      color: theme.series,
      textStyle: { fontFamily: v('--font') },
      animationDuration: 240,
      ...option,
      grid: { left: 8, right: 16, top: option.legend ? 56 : 36, bottom: 0, containLabel: true, ...(option.grid as object) },
      legend: option.legend && { top: 0, left: 0, textStyle: { color: v('--c-regular') }, ...(option.legend as object) },
      tooltip: { backgroundColor: v('--c-surface'), borderColor: v('--c-hairline'), textStyle: { color: v('--c-ink') }, ...(option.tooltip as object) },
      xAxis: option.xAxis && styled(option.xAxis),
      yAxis: option.yAxis && styled(option.yAxis),
    },
    true,
  )
}

onMounted(() => {
  chart = init(el.value!)
  render()
  observer = new ResizeObserver(() => chart?.resize())
  observer.observe(el.value!)
})
onBeforeUnmount(() => {
  observer?.disconnect()
  chart?.dispose()
})
// After the theme's variables have been written.
watch([() => props.option, isDark, brandColors], render, { flush: 'post' })
</script>

<template>
  <div ref="el" role="img" :aria-label="label" :style="{ height: `${height ?? 260}px`, width: '100%' }" />
</template>
