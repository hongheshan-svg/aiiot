<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import BarList from '@/components/BarList.vue'
import CharacterAvatar from '@/components/CharacterAvatar.vue'
import ChartBox, { type ChartTheme } from '@/components/ChartBox.vue'
import StatTile from '@/components/StatTile.vue'
import { useFormat } from '@/lib/format'
import type { DashboardProps } from '../types'

const props = defineProps<DashboardProps>()
const { t, locale } = useI18n()
const fmt = useFormat()

const v = (id: string) => props.metrics.values[id] ?? 0
const series = (id: string) => props.metrics.series[id] ?? { labels: [], values: [] }
const day = (iso: string) => new Intl.DateTimeFormat(locale.value, { month: 'numeric', day: 'numeric' }).format(new Date(`${iso}T12:00:00`))

const trend = computed(() => {
  const data = series('conversations')
  const [y, x] = [t('ws.toys.dashboard.conversationUnit'), t('ws.toys.dashboard.dateUnit')]
  return () => ({
    tooltip: { trigger: 'axis' },
    grid: { bottom: 18 },
    xAxis: { type: 'category', name: x, nameLocation: 'middle', nameGap: 28, boundaryGap: false, data: data.labels.map(day) },
    yAxis: { type: 'value', name: y, nameTextStyle: { align: 'left' } },
    series: [{ name: y, type: 'line', smooth: true, symbol: 'circle', symbolSize: 6, lineStyle: { width: 2.5 }, areaStyle: { opacity: 0.14 }, data: data.values }],
  })
})

const byHour = computed(() => {
  const data = series('conversations_by_hour')
  const [y, x] = [t('ws.toys.dashboard.conversationUnit'), t('ws.toys.dashboard.hourUnit')]
  return (theme: ChartTheme) => ({
    tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
    grid: { bottom: 18 },
    xAxis: { type: 'category', name: x, nameLocation: 'middle', nameGap: 28, data: data.labels.map((l) => l.slice(0, 2)) },
    yAxis: { type: 'value', name: y, nameTextStyle: { align: 'left' } },
    series: [{ name: y, type: 'bar', barWidth: '60%', itemStyle: { color: theme.series[0], borderRadius: [4, 4, 0, 0] }, data: data.values }],
  })
})

const latency = computed(() => {
  const [p50, p95] = [series('latency_p50'), series('latency_p95')]
  const names = [t('ws.toys.dashboard.median'), t('ws.toys.dashboard.p95')]
  const unit = t('ws.toys.dashboard.msUnit')
  return () => ({
    legend: {},
    tooltip: { trigger: 'axis', valueFormatter: (n: number) => `${n} ${unit}` },
    xAxis: { type: 'category', boundaryGap: false, data: p50.labels.map(day) },
    yAxis: { type: 'value', name: unit, nameTextStyle: { align: 'right' } },
    series: [
      // Told apart by dash and marker as well as colour.
      { name: names[0], type: 'line', symbol: 'circle', symbolSize: 5, data: p50.values },
      { name: names[1], type: 'line', symbol: 'triangle', symbolSize: 7, lineStyle: { type: 'dashed' }, data: p95.values },
    ],
  })
})

const characters = computed(() => props.metrics.breakdowns.characters ?? [])
const firmware = computed(() => props.metrics.breakdowns.firmware ?? [])
const usage = computed(() => [
  { label: t('ws.toys.dashboard.asr'), value: t('ws.toys.dashboard.minutes', { n: fmt.number(v('asr_minutes')) }) },
  { label: t('ws.toys.dashboard.tts'), value: t('ws.toys.dashboard.characterCount', { n: fmt.number(v('tts_characters')) }) },
  { label: t('ws.toys.dashboard.llm'), value: t('ws.toys.dashboard.tokens', { n: fmt.number(v('llm_tokens')) }) },
])
</script>

<template>
  <div class="stack">
    <div class="tiles">
      <StatTile icon="chat" tone="blue" :label="t('ws.toys.dashboard.conversations')" :value="fmt.number(v('conversations_today'))" />
      <StatTile icon="mic" tone="purple" :label="t('ws.toys.dashboard.active')" :value="fmt.number(v('active_today'))" :of="fmt.number(v('total'))" />
      <StatTile icon="sparkle" tone="green" :label="t('ws.toys.dashboard.newly')" :value="fmt.number(v('new_7d'))" />
      <StatTile icon="shield" tone="orange" :label="t('ws.toys.dashboard.blocked')" :value="fmt.number(v('blocked'))" :note="t('ws.toys.dashboard.blockedNote')" />
    </div>

    <div class="split">
      <section class="card">
        <div class="card-head"><h2>{{ t('ws.toys.dashboard.trend') }}</h2></div>
        <ChartBox :option="trend" :label="t('ws.toys.dashboard.trend')" :height="280" />
      </section>
      <section class="card">
        <div class="card-head"><h2>{{ t('ws.toys.dashboard.characters') }}</h2></div>
        <p class="small muted note">{{ t('ws.toys.dashboard.charactersNote') }}</p>
        <BarList :items="characters">
          <template #lead="{ item }"><CharacterAvatar :name="item.label" :hue="item.hue ?? 220" :size="38" /></template>
        </BarList>
      </section>
    </div>

    <div class="split">
      <section class="card">
        <div class="card-head"><h2>{{ t('ws.toys.dashboard.byHour') }}</h2></div>
        <ChartBox :option="byHour" :label="t('ws.toys.dashboard.byHour')" :height="240" />
      </section>
      <section class="card">
        <div class="card-head"><h2>{{ t('ws.toys.dashboard.latency') }}</h2></div>
        <p class="small muted note">{{ t('ws.toys.dashboard.latencyNote') }}</p>
        <div class="row latency">
          <span><strong class="num">{{ fmt.number(v('latency_p50_ms')) }}</strong> <span class="small muted">{{ t('ws.toys.dashboard.msUnit') }} · {{ t('ws.toys.dashboard.median') }}</span></span>
          <span><strong class="num">{{ fmt.number(v('latency_p95_ms')) }}</strong> <span class="small muted">{{ t('ws.toys.dashboard.msUnit') }} · {{ t('ws.toys.dashboard.p95') }}</span></span>
        </div>
        <ChartBox :option="latency" :label="t('ws.toys.dashboard.latency')" :height="170" />
      </section>
    </div>

    <div class="split">
      <section class="card">
        <div class="card-head"><h2>{{ t('ws.toys.dashboard.usage') }}</h2></div>
        <dl class="usage">
          <div v-for="u in usage" :key="u.label">
            <dt class="small muted">{{ u.label }}</dt>
            <dd class="num">{{ u.value }}</dd>
          </div>
        </dl>
      </section>
      <section class="card">
        <div class="card-head"><h2>{{ t('ws.toys.dashboard.firmware') }}</h2></div>
        <BarList :items="firmware" mono />
      </section>
    </div>
  </div>
</template>

<style scoped>
.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(190px, 1fr));
  gap: var(--s-m);
}
.split {
  display: grid;
  grid-template-columns: minmax(0, 1.8fr) minmax(280px, 1fr);
  gap: var(--s-l);
}
.note {
  margin: calc(-1 * var(--s-xs)) 0 var(--s-m);
}
.latency {
  gap: var(--s-l);
}
.latency strong {
  font-size: 24px;
  color: var(--c-ink);
}
.usage {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-l) 40px;
  margin: 0;
}
dd {
  margin: var(--s-xxs) 0 0;
  font-size: 20px;
  font-weight: 700;
  color: var(--c-ink);
}
@media (max-width: 1180px) {
  .split {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
