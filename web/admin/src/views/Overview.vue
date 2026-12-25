<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import AppIcon from '@/components/AppIcon.vue'
import AsyncState from '@/components/AsyncState.vue'
import CategoryIcon from '@/components/CategoryIcon.vue'
import ChartBox, { type ChartTheme } from '@/components/ChartBox.vue'
import PageHeader from '@/components/PageHeader.vue'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { categoryKey } from '@/registry/categories'
import { useSession } from '@/stores/session'

const { t, locale } = useI18n()
const fmt = useFormat()
const session = useSession()
const { data, loading, error, reload } = useAsync(() => api.overview.get())
const hasVoice = computed(() => session.context?.capabilities.includes('voice') ?? false)
const isEmpty = computed(() => data.value !== undefined && data.value.by_category.length === 0)

const day = (iso: string) => new Intl.DateTimeFormat(locale.value, { month: 'numeric', day: 'numeric' }).format(new Date(`${iso}T12:00:00`))

const trendOption = computed(() => {
  const trend = data.value?.trend ?? []
  const names = [t('overview.conversations'), t('overview.photos')]
  return () => ({
    legend: {},
    tooltip: { trigger: 'axis' },
    xAxis: { type: 'category', boundaryGap: false, data: trend.map((p) => day(p.day)) },
    yAxis: { type: 'value' },
    series: [
      { name: names[0], type: 'line', showSymbol: false, lineStyle: { width: 2 }, areaStyle: { opacity: 0.08 }, data: trend.map((p) => p.conversations) },
      { name: names[1], type: 'line', showSymbol: false, lineStyle: { width: 2 }, data: trend.map((p) => p.photos) },
    ],
  })
})

const onlineOption = computed(() => {
  const rows = [...(data.value?.by_category ?? [])].reverse()
  const labels = rows.map((r) => t(`category.${categoryKey(r.category)}`))
  const name = t('overview.onlineRate')
  return (theme: ChartTheme) => ({
    tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' }, valueFormatter: (v: number) => `${v}%` },
    grid: { top: 0, right: 48 },
    xAxis: { type: 'value', max: 100, axisLabel: { show: false }, splitLine: { show: false } },
    yAxis: { type: 'category', data: labels, axisLine: { show: false } },
    series: [
      {
        name,
        type: 'bar',
        barWidth: 14,
        showBackground: true,
        backgroundStyle: { color: 'rgba(128,128,128,0.12)', borderRadius: 4 },
        itemStyle: { color: theme.series[0], borderRadius: [0, 4, 4, 0] },
        label: { show: true, position: 'right', formatter: '{c}%', color: theme.text },
        data: rows.map((r) => Math.round((r.online / r.total) * 100)),
      },
    ],
  })
})

const eventIcon = { online: 'wifi', offline: 'wifi', event: 'info', command: 'play', property: 'gauge', message: 'chat', alarm: 'alert' } as const
</script>

<template>
  <PageHeader :title="t('nav.overview')" :subtitle="t('overview.subtitle')" />

  <AsyncState :loading="loading" :error="error" :rows="10" @retry="reload">
    <div v-if="isEmpty" class="card">
      <AsyncState :loading="false" :error="null" empty :empty-text="t('overview.empty')">
        <template #empty-action>
          <router-link to="/products"><el-button type="primary">{{ t('overview.seeProducts') }}</el-button></router-link>
        </template>
      </AsyncState>
    </div>

    <div v-else-if="data" class="stack">
      <div class="stats">
        <router-link v-for="row in data.by_category" :key="row.category" to="/devices" class="card stat">
          <CategoryIcon :category="row.category" :size="38" />
          <div class="stat-body">
            <span class="small muted">{{ t(`category.${categoryKey(row.category)}`) }}</span>
            <span class="figure">{{ fmt.number(row.online) }}<small> / {{ fmt.number(row.total) }}</small></span>
            <span class="tiny muted">{{ t('overview.onlineTotal') }}</span>
          </div>
        </router-link>
        <div v-if="hasVoice" class="card stat">
          <span class="circle" style="background: var(--tone-blue)"><AppIcon name="chat" :size="20" /></span>
          <div class="stat-body">
            <span class="small muted">{{ t('overview.conversationsToday') }}</span>
            <span class="figure">{{ fmt.number(data.conversations_today) }}</span>
          </div>
        </div>
        <div class="card stat">
          <span class="circle" style="background: var(--tone-red)"><AppIcon name="bell" :size="20" /></span>
          <div class="stat-body">
            <span class="small muted ellipsis">{{ t('overview.openAlarms') }}</span>
            <span class="figure">{{ fmt.number(data.open_alarms.length) }}</span>
          </div>
        </div>
      </div>

      <div class="charts" :class="{ single: !hasVoice }">
        <section v-if="hasVoice" class="card">
          <div class="card-head"><h2>{{ t('overview.trend') }}</h2></div>
          <ChartBox :option="trendOption" :label="t('overview.trend')" />
          <details class="small">
            <summary class="muted">{{ t('common.showTable') }}</summary>
            <el-table :data="data.trend" max-height="220" size="small">
              <el-table-column :label="t('overview.day')"><template #default="{ row }">{{ day(row.day) }}</template></el-table-column>
              <el-table-column :label="t('overview.conversations')" prop="conversations" />
              <el-table-column :label="t('overview.photos')" prop="photos" />
            </el-table>
          </details>
        </section>
        <section class="card">
          <div class="card-head"><h2>{{ t('overview.onlineRate') }}</h2></div>
          <ChartBox :option="onlineOption" :label="t('overview.onlineRate')" :height="Math.max(120, data.by_category.length * 56)" />
        </section>
      </div>

      <div class="grid grid-2">
        <section class="card">
          <div class="card-head"><h2>{{ t('overview.alarms') }}</h2></div>
          <p v-if="!data.open_alarms.length" class="muted">{{ t('overview.noAlarms') }}</p>
          <ul class="list">
            <li v-for="alarm in data.open_alarms" :key="alarm.id">
              <el-tag :type="alarm.level === 'critical' ? 'danger' : 'warning'" disable-transitions>{{ t(`alarm.${alarm.level}`) }}</el-tag>
              <div class="grow">
                <div>{{ alarm.title }}</div>
                <router-link :to="`/devices/${alarm.device_id}`" class="small">{{ alarm.device_name }}</router-link>
              </div>
              <div class="side small muted">
                <div>{{ fmt.relative(alarm.started_at) }}</div>
                <div>{{ t(alarm.acknowledged ? 'alarm.acknowledged' : 'alarm.unacknowledged') }}</div>
              </div>
            </li>
          </ul>
        </section>
        <section class="card">
          <div class="card-head"><h2>{{ t('overview.recent') }}</h2></div>
          <ul class="list">
            <li v-for="event in data.recent_events" :key="event.id">
              <AppIcon :name="eventIcon[event.type]" :size="16" class="muted" />
              <div class="grow">
                <div>{{ event.detail }}</div>
                <router-link :to="`/devices/${event.device_id}`" class="small">{{ event.device_name }}</router-link>
              </div>
              <div class="side small muted">{{ fmt.relative(event.time) }}</div>
            </li>
          </ul>
        </section>
      </div>
    </div>
  </AsyncState>
</template>

<style scoped>
.stats {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
  gap: var(--s-m);
}
.stat {
  display: flex;
  align-items: flex-start;
  gap: var(--s-m);
  padding: var(--s-l);
  color: inherit;
  text-decoration: none;
}
.stat-body {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.figure {
  font-size: 28px;
  line-height: 36px;
  font-weight: 700;
  color: var(--c-ink);
}
.figure small {
  font-size: 15px;
  font-weight: 500;
  color: var(--c-secondary);
}
.circle {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 38px;
  height: 38px;
  border-radius: 50%;
  color: #fff;
}
.charts {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(0, 1fr);
  gap: var(--s-l);
  align-items: start;
}
.charts.single,
.charts:has(> :only-child) {
  grid-template-columns: minmax(0, 1fr);
}
@media (max-width: 1180px) {
  .charts {
    grid-template-columns: minmax(0, 1fr);
  }
}
summary {
  cursor: pointer;
}
.list {
  margin: 0;
  padding: 0;
  list-style: none;
}
.list li {
  display: flex;
  align-items: center;
  gap: var(--s-m);
  padding: var(--s-s) 0;
}
.list li + li {
  border-top: 1px solid var(--c-hairline);
}
.grow {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--c-ink);
}
.side {
  flex: none;
  text-align: right;
}
</style>
