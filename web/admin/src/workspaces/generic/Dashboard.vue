<script setup lang="ts">
// Generated: counts, the key numbers of the thing model added up, and their
// course over a day. Nothing here knows what the hardware is.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import ChartBox, { type ChartTheme } from '@/components/ChartBox.vue'
import StatTile from '@/components/StatTile.vue'
import { dashboardFigures, isNumeric } from '@/derive/model'
import { useFormat } from '@/lib/format'
import type { DashboardProps } from '../types'

const props = defineProps<DashboardProps>()
const { t } = useI18n()
const fmt = useFormat()

const v = (id: string) => props.metrics.values[id] ?? 0
const figures = computed(() => dashboardFigures(props.products))
const charted = computed(() => figures.value.filter((f) => isNumeric(f.property)).slice(0, 2))
const withUnit = (value: number, unit?: string) => `${fmt.number(value)}${unit ? ` ${unit}` : ''}`

function line(labels: string[], values: number[], y: string, minInterval = 0) {
  const x = t('ws.generic.hour')
  return (theme: ChartTheme) => ({
    tooltip: { trigger: 'axis' },
    grid: { bottom: 18 },
    xAxis: { type: 'category', name: x, nameLocation: 'middle', nameGap: 28, boundaryGap: false, data: labels },
    yAxis: { type: 'value', name: y, scale: true, minInterval, nameTextStyle: { align: 'left' } },
    series: [{ name: y, type: 'line', showSymbol: false, lineStyle: { width: 2, color: theme.text }, itemStyle: { color: theme.text }, data: values }],
  })
}
const online = computed(() => {
  const s = props.metrics.series.online ?? { labels: [], values: [] }
  return line(s.labels, s.values, t('ws.generic.count'), 1)
})
const charts = computed(() =>
  charted.value.map((f) => {
    const s = props.metrics.series[`property.${f.id}`] ?? { labels: [], values: [] }
    return { id: f.id, title: t('ws.generic.trend', { name: f.property.name }), option: line(s.labels, s.values, f.property.unit ?? '') }
  }),
)
</script>

<template>
  <div class="stack">
    <div class="tiles">
      <StatTile :label="t('ws.generic.total')" :value="fmt.number(v('total'))" />
      <StatTile :label="t('ws.generic.online')" :value="fmt.number(v('online'))" />
      <StatTile :label="t('ws.generic.onlineRate')" :value="`${Math.round((v('online') / (v('total') || 1)) * 100)}%`" />
      <StatTile :label="t('ws.generic.newWeek')" :value="fmt.number(v('new_7d'))" />
    </div>

    <div v-if="figures.length" class="tiles">
      <StatTile
        v-for="f in figures"
        :key="f.id"
        :label="t(`ws.generic.${f.kind}`, { name: f.property.name })"
        :value="f.kind === 'on' ? fmt.number(v(f.metric)) : withUnit(v(f.metric), f.property.unit)"
        :of="f.kind === 'on' ? fmt.number(v('total')) : undefined"
      />
    </div>
    <p class="small muted">{{ t(figures.length ? 'ws.generic.generatedFrom' : 'ws.generic.noKey') }}</p>

    <div class="grid charts">
      <section class="card">
        <div class="card-head"><h2>{{ t('ws.generic.onlineChart') }}</h2></div>
        <ChartBox :option="online" :label="t('ws.generic.onlineChart')" :height="220" />
      </section>
      <section v-for="c in charts" :key="c.id" class="card">
        <div class="card-head"><h2>{{ c.title }}</h2></div>
        <ChartBox :option="c.option" :label="c.title" :height="220" />
      </section>
    </div>
  </div>
</template>

<style scoped>
.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  gap: var(--s-m);
}
p {
  margin: calc(-1 * var(--s-xs)) 0 0;
}
.charts {
  grid-template-columns: repeat(auto-fit, minmax(380px, 1fr));
}
</style>
