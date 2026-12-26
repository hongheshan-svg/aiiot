<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { SiteNode } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import ChartBox, { type ChartTheme } from '@/components/ChartBox.vue'
import StatTile from '@/components/StatTile.vue'
import { useFormat } from '@/lib/format'
import { devicePath, linePath } from '@/lib/paths'
import { useAsync } from '@/lib/useAsync'
import type { DashboardProps } from '../types'
import SiteState from './SiteState.vue'

const props = defineProps<DashboardProps>()
const { t, locale } = useI18n()
const fmt = useFormat()
const sites = useAsync(() => api.devices.tree({ categories: props.line.categories }))

const v = (id: string) => props.metrics.values[id] ?? 0
const series = (id: string) => props.metrics.series[id] ?? { labels: [], values: [] }
const day = (iso: string) => new Intl.DateTimeFormat(locale.value, { month: 'numeric', day: 'numeric' }).format(new Date(`${iso}T12:00:00`))
const clock = (iso: string) => new Intl.DateTimeFormat(locale.value, { hour: '2-digit', minute: '2-digit' }).format(new Date(iso))
const megabytes = (mb: number) => `${fmt.number(Math.round(mb / 102.4) / 10)} GB`

const rate = computed(() => {
  const data = series('samples')
  const [y, x] = [t('ws.industrial.dashboard.sampleUnit'), t('ws.industrial.dashboard.timeUnit')]
  return () => ({
    tooltip: { trigger: 'axis' },
    grid: { bottom: 18 },
    xAxis: { type: 'category', name: x, nameLocation: 'middle', nameGap: 28, boundaryGap: false, data: data.labels.map(clock) },
    yAxis: { type: 'value', name: y, nameTextStyle: { align: 'left' } },
    series: [{ name: y, type: 'line', step: 'end', showSymbol: false, lineStyle: { width: 2 }, data: data.values }],
  })
})

const signal = computed(() => {
  const data = [...(props.metrics.breakdowns.signal ?? [])].reverse()
  const labels = data.map((s) => t(`ws.industrial.signal.${s.id}`))
  const name = t('ws.industrial.dashboard.gatewayUnit')
  return (theme: ChartTheme) => ({
    tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
    grid: { top: 4, right: 32, bottom: 18 },
    xAxis: { type: 'value', name, nameLocation: 'middle', nameGap: 26, minInterval: 1 },
    yAxis: { type: 'category', data: labels, axisLine: { show: false } },
    series: [{ name, type: 'bar', barWidth: 14, itemStyle: { color: theme.series[0] }, label: { show: true, position: 'right', color: theme.text }, data: data.map((s) => s.value) }],
  })
})

const cellular = computed(() => {
  const data = series('cellular')
  const y = 'MB'
  return (theme: ChartTheme) => ({
    tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
    xAxis: { type: 'category', data: data.labels.map(day) },
    yAxis: { type: 'value', name: y, nameTextStyle: { align: 'right' } },
    series: [{ name: y, type: 'bar', barWidth: '55%', itemStyle: { color: theme.series[2] }, data: data.values }],
  })
})

const reasons = (site: { reasons: { code: string; device_name: string }[] }) =>
  [...new Set(site.reasons.map((r) => t(`ws.industrial.site.reason.${r.code}`, { name: r.device_name })))]
/** A site with nothing to report is not therefore well: it may never have connected. */
const summary = (site: SiteNode) =>
  site.state === 'ok' ? t('ws.industrial.site.allGood') : t(`ws.industrial.site.state.${site.state}`, { n: site.offline, m: site.total })
</script>

<template>
  <div class="stack">
    <div class="tiles">
      <StatTile :label="t('ws.industrial.dashboard.gateways')" :value="fmt.number(v('gateways_online'))" :of="fmt.number(v('gateways'))" icon="wifi" tone="orange" />
      <StatTile :label="t('ws.industrial.dashboard.instruments')" :value="fmt.number(v('instruments_answering'))" :of="fmt.number(v('instruments'))" icon="gauge" tone="green" />
      <StatTile :label="t('ws.industrial.dashboard.samples')" :value="fmt.number(v('samples_per_minute'))" icon="share" tone="blue" />
      <StatTile
        :label="t('ws.industrial.dashboard.alarms')"
        :value="fmt.number(v('alarms'))"
        :note="`${t('ws.industrial.dashboard.critical', { n: v('alarms_critical') })} · ${t('ws.industrial.dashboard.warning', { n: v('alarms_warning') })}`"
        icon="bell"
        tone="purple"
        :alert="v('alarms_critical') > 0"
      />
    </div>

    <div class="split">
      <div class="stack">
        <section class="card">
          <div class="card-head">
            <h2>{{ t('ws.industrial.dashboard.sites') }}</h2>
            <span class="tiny muted">{{ t('ws.industrial.dashboard.sitesNote') }}</span>
          </div>
          <AsyncState :loading="sites.loading.value" :error="sites.error.value" :empty="!sites.data.value?.length" @retry="sites.reload">
            <div class="matrix">
              <el-tooltip v-for="site in sites.data.value" :key="site.id" placement="top">
                <template #content>
                  <div v-for="line in reasons(site)" :key="line">{{ line }}</div>
                  <div v-if="!site.reasons.length">{{ summary(site) }}</div>
                </template>
                <router-link :to="{ path: linePath(line.id, 'devices'), query: { site: site.id } }" class="site" :class="site.state">
                  <SiteState :state="site.state" :offline="site.offline" :total="site.total" />
                  <strong>{{ site.name }}</strong>
                  <span class="tiny muted">{{ reasons(site)[0] ?? summary(site) }}</span>
                </router-link>
              </el-tooltip>
            </div>
          </AsyncState>
        </section>
        <section class="card">
          <div class="card-head"><h2>{{ t('ws.industrial.dashboard.rate') }}</h2></div>
          <ChartBox :option="rate" :label="t('ws.industrial.dashboard.rate')" :height="220" />
        </section>
      </div>

      <section class="card">
        <div class="card-head">
          <h2>{{ t('ws.industrial.dashboard.latest') }}</h2>
          <router-link :to="linePath(line.id, 'alarms')" class="small">{{ t('ws.industrial.dashboard.allAlarms') }}</router-link>
        </div>
        <p v-if="!alarms.length" class="muted">{{ t('ws.industrial.dashboard.noAlarms') }}</p>
        <ul class="alarms">
          <li v-for="a in alarms.slice(0, 5)" :key="a.id" :class="a.level">
            <span class="row">
              <el-tag :type="a.level === 'critical' ? 'danger' : 'warning'" size="small" disable-transitions>{{ t(`alarm.${a.level}`) }}</el-tag>
              <span class="tiny muted">{{ fmt.relative(a.started_at) }}</span>
            </span>
            <span class="title">{{ a.title }}</span>
            <router-link :to="devicePath(line.id, a.device_id)" class="small">{{ a.device_name }}</router-link>
          </li>
        </ul>
      </section>
    </div>

    <div class="grid pair">
      <section class="card">
        <div class="card-head"><h2>{{ t('ws.industrial.dashboard.signal') }}</h2></div>
        <ChartBox :option="signal" :label="t('ws.industrial.dashboard.signal')" :height="220" />
      </section>
      <section class="card">
        <div class="card-head">
          <h2>{{ t('ws.industrial.dashboard.cellular') }}</h2>
          <span class="small muted">{{ t('ws.industrial.dashboard.used', { used: megabytes(v('cellular_mb')), quota: megabytes(v('cellular_quota_mb')) }) }}</span>
        </div>
        <el-progress :percentage="Math.round((v('cellular_mb') / (v('cellular_quota_mb') || 1)) * 100)" :stroke-width="10" />
        <p class="small muted">{{ t('ws.industrial.dashboard.daily') }}</p>
        <ChartBox :option="cellular" :label="t('ws.industrial.dashboard.daily')" :height="150" />
      </section>
    </div>
  </div>
</template>

<style scoped>
.tiles {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: var(--s-m);
}
.split {
  display: grid;
  grid-template-columns: minmax(0, 1.8fr) minmax(260px, 1fr);
  gap: var(--s-l);
  align-items: start;
}
.pair {
  grid-template-columns: repeat(2, minmax(0, 1fr));
  align-items: start;
}
.card-head {
  flex-wrap: wrap;
}
.matrix {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(168px, 1fr));
  gap: var(--s-xs);
}
.site {
  display: flex;
  flex-direction: column;
  gap: var(--s-xxs);
  padding: var(--s-s) var(--s-m);
  border: 1px solid var(--c-hairline);
  border-left-width: 6px;
  border-radius: 10px;
  color: var(--c-ink);
  text-decoration: none;
}
.site.ok {
  border-left-color: var(--c-success);
}
.site.never {
  border-left-color: var(--c-secondary);
}
.site.offline {
  border-left-color: var(--c-alert-text);
}
.site.warning {
  border-left-color: var(--c-warning);
  background: var(--c-warning-tint);
}
.site.critical {
  border-left-color: var(--c-alert-text);
  background: var(--c-alert-tint);
}
.alarms {
  margin: 0;
  padding: 0;
  list-style: none;
}
.alarms li {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  padding: var(--s-xs) 0;
}
.alarms li + li {
  border-top: 1px solid var(--c-hairline);
}
.title {
  color: var(--c-ink);
}
@media (max-width: 1180px) {
  .tiles {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .split,
  .pair {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
