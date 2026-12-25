<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import ChartBox, { type ChartTheme } from '@/components/ChartBox.vue'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import type { DashboardProps } from '../types'
import ItemStrip from './ItemStrip.vue'

const props = defineProps<DashboardProps>()
const { t, locale } = useI18n()
const fmt = useFormat()

/** The latest finds of the devices used most today. */
const finds = useAsync(async () => {
  const page = await api.devices.list({ categories: props.line.categories, sort: 'learning_time', limit: 6 })
  const summaries = await api.devices.summaries(page.items.map((d) => d.id))
  const seen = new Set<string>()
  return page.items
    .flatMap((d) => summaries[d.id]?.recent_items?.slice(0, 2) ?? [])
    .filter((item) => !seen.has(item.id) && seen.add(item.id))
    .slice(0, 6)
})

const v = (id: string) => props.metrics.values[id] ?? 0
const popular = computed(() => props.metrics.breakdowns.categories ?? [])
const bilingual = computed(() => Math.round((v('bilingual') / (v('total') || 1)) * 100))
const day = (iso: string) => new Intl.DateTimeFormat(locale.value, { month: 'numeric', day: 'numeric' }).format(new Date(`${iso}T12:00:00`))

const trend = computed(() => {
  const data = props.metrics.series.learning_minutes ?? { labels: [], values: [] }
  const [y, x] = [t('ws.learning.dashboard.minuteAxis'), t('ws.learning.dashboard.dateAxis')]
  return (theme: ChartTheme) => ({
    tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
    grid: { bottom: 18 },
    xAxis: { type: 'category', name: x, nameLocation: 'middle', nameGap: 28, data: data.labels.map(day) },
    yAxis: { type: 'value', name: y, nameTextStyle: { align: 'left' } },
    series: [{ name: y, type: 'bar', barWidth: '55%', itemStyle: { color: theme.series[3], borderRadius: [8, 8, 0, 0] }, data: data.values }],
  })
})
</script>

<template>
  <div class="stack">
    <div class="hero">
      <section class="card time">
        <span>{{ t('ws.learning.dashboard.minutes') }}</span>
        <strong class="num">{{ fmt.number(v('learning_minutes')) }}</strong>
        <span>{{ t('ws.learning.dashboard.minutesUnit') }}</span>
      </section>
      <dl class="figures">
        <div class="card">
          <dt>{{ t('ws.learning.dashboard.recognised') }}</dt>
          <dd class="num">{{ fmt.number(v('recognised_today')) }}</dd>
        </div>
        <div class="card">
          <dt>{{ t('ws.learning.dashboard.newItems') }}</dt>
          <dd class="num">{{ fmt.number(v('new_items')) }}</dd>
        </div>
        <div class="card">
          <dt>{{ t('ws.learning.dashboard.active') }}</dt>
          <dd class="num">{{ fmt.number(v('active_today')) }}<small> / {{ fmt.number(v('total')) }}</small></dd>
        </div>
        <div class="card">
          <dt>{{ t('ws.learning.dashboard.bilingual') }}</dt>
          <dd class="num">{{ bilingual }}%</dd>
          <el-progress :percentage="bilingual" :show-text="false" color="var(--chart-4)" />
          <span class="tiny muted">{{ t('ws.learning.dashboard.bilingualNote', { n: fmt.number(v('bilingual')), total: fmt.number(v('total')) }) }}</span>
        </div>
      </dl>
    </div>

    <section class="card">
      <div class="card-head">
        <h2>{{ t('ws.learning.dashboard.popular') }}</h2>
        <span class="small muted">{{ t('ws.learning.dashboard.popularNote') }}</span>
      </div>
      <p v-if="!popular.length" class="muted">{{ t('ws.learning.dashboard.none') }}</p>
      <ol class="popular">
        <li v-for="(c, i) in popular" :key="c.id" :style="{ '--hue': c.hue ?? 260, flexGrow: c.value }">
          <span class="rank tiny">{{ i + 1 }}</span>
          <strong class="ellipsis" :title="c.label">{{ c.label }}</strong>
          <span class="num">{{ t('ws.learning.dashboard.times', { n: fmt.number(c.value) }) }}</span>
        </li>
      </ol>
    </section>

    <section class="card">
      <div class="card-head"><h2>{{ t('ws.learning.dashboard.discoveries') }}</h2></div>
      <AsyncState :loading="finds.loading.value" :error="finds.error.value" :empty="!finds.data.value?.length" :empty-text="t('ws.learning.dashboard.none')" @retry="finds.reload">
        <ItemStrip :items="finds.data.value ?? []" />
      </AsyncState>
    </section>

    <section class="card">
      <div class="card-head"><h2>{{ t('ws.learning.dashboard.trend') }}</h2></div>
      <ChartBox :option="trend" :label="t('ws.learning.dashboard.trend')" :height="220" />
    </section>
  </div>
</template>

<style scoped>
.hero {
  display: grid;
  grid-template-columns: minmax(240px, 1fr) minmax(0, 2fr);
  gap: var(--s-l);
}
.time {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  color: #fff;
  background: linear-gradient(150deg, #7c5ce6, #4b2fb8);
}
.time strong {
  font-size: 60px;
  line-height: 72px;
}
.figures {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--s-m);
  margin: 0;
}
.figures .card {
  padding: var(--s-ml) var(--s-l);
}
dt {
  font-size: 13px;
  color: var(--c-secondary);
}
dd {
  margin: var(--s-xxs) 0;
  font-size: 28px;
  font-weight: 700;
  color: var(--c-ink);
}
dd small {
  font-size: 15px;
  font-weight: 500;
  color: var(--c-secondary);
}
.popular {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-s);
  margin: 0;
  padding: 0;
  list-style: none;
}
.popular li {
  display: flex;
  flex-basis: 130px;
  flex-direction: column;
  min-width: 0;
  padding: var(--s-ml) var(--s-l);
  border-radius: 16px;
  color: #fff;
  background: linear-gradient(150deg, hsl(var(--hue) 50% 40%), hsl(var(--hue) 58% 28%));
}
.popular strong {
  font-size: 18px;
  line-height: 26px;
}
@media (max-width: 900px) {
  .hero {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
