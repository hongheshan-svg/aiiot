<script setup lang="ts">
// All product lines at once: a card each, and what needs attention among them.
import { computed, defineAsyncComponent, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api } from '@/api'
import AppIcon from '@/components/AppIcon.vue'
import AsyncState from '@/components/AsyncState.vue'
import LineBadge from '@/components/LineBadge.vue'
import PageHeader from '@/components/PageHeader.vue'
import { alarmTone } from '@/lib/alarms'
import { useFormat } from '@/lib/format'
import { useLineWords } from '@/lib/lines'
import { findPath, linePath } from '@/lib/paths'
import { ALARM_REFRESH_MS, useAutoRefresh } from '@/lib/refresh'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import { generic } from '@/workspaces/registry'

const Totals = defineAsyncComponent(() => import('./Totals.vue'))
const { t } = useI18n()
const fmt = useFormat()
const router = useRouter()
const session = useSession()
const words = useLineWords()

const { data, loading, error, reload, refresh } = useAsync(async () => {
  const [metrics, alarms] = await Promise.all([
    Promise.all(session.lines.map((l) => api.lines.metrics(l.categories))),
    api.alarms.list(),
  ])
  return { metrics, alarms }
})
useAutoRefresh(refresh, ALARM_REFRESH_MS * 3)
const cards = computed(() =>
  session.lines.flatMap((line, i) => {
    const metrics = data.value?.metrics[i]
    if (!metrics) return []
    // Without the server's figures, every line shows what can be counted.
    const figures = api.features.lineFigures
      ? line.module.headline(metrics)
      : [...generic.headline(metrics), { label: 'dashboard.alarms', value: metrics.values.alarms ?? 0, alert: (metrics.values.alarms_critical ?? 0) > 0 }]
    return [{ line, figures }]
  }),
)
const lineOf = (category: string) => session.lines.find((l) => l.categories.includes(category))

const search = ref('')
const find = () => router.push({ path: '/platform/search', query: search.value ? { q: search.value } : {} })
const steps = ['protocol', 'model', 'console']
</script>

<template>
  <PageHeader :title="t('platform.title')" :subtitle="t('platform.subtitle')">
    <el-input v-if="session.lines.length" v-model="search" class="search" :placeholder="t('platform.find')" :aria-label="t('platform.find')" @keyup.enter="find">
      <template #prefix><AppIcon name="search" :size="14" /></template>
    </el-input>
    <router-link to="/platform/onboarding">
      <el-button type="primary"><AppIcon name="plus" :size="14" class="lead" />{{ t('nav.onboarding') }}</el-button>
    </router-link>
  </PageHeader>

  <section v-if="!session.lines.length" class="card welcome">
    <h2>{{ t('platform.emptyTitle') }}</h2>
    <p class="muted">{{ t('platform.emptyText') }}</p>
    <ol>
      <li v-for="(step, i) in steps" :key="step">
        <span class="n num">{{ i + 1 }}</span>
        <strong>{{ t(`platform.steps.${step}.title`) }}</strong>
        <span class="small muted">{{ t(`platform.steps.${step}.text`) }}</span>
      </li>
    </ol>
    <div class="row">
      <router-link to="/platform/onboarding"><el-button type="primary" size="large">{{ t('platform.first') }}</el-button></router-link>
      <router-link to="/platform/catalog"><el-button size="large">{{ t('nav.catalog') }}</el-button></router-link>
    </div>
  </section>

  <AsyncState v-else :loading="loading" :error="error" :rows="10" @retry="reload">
    <div v-if="data" class="stack">
      <div class="lines">
        <router-link v-for="card in cards" :key="card.line.id" :to="linePath(card.line.id)" class="card line" :style="{ '--stripe': `var(--tone-${card.line.tone})` }">
          <span class="head">
            <LineBadge :icon="card.line.icon" :tone="card.line.tone" :size="42" />
            <span>
              <strong>{{ words.name(card.line) }}</strong>
              <span class="tiny muted">{{ t(card.line.generic ? 'ws.generic.badge' : 'platform.tailored') }}</span>
            </span>
          </span>
          <span class="figures">
            <span v-for="f in card.figures" :key="f.label">
              <span class="figure num" :class="{ alert: f.alert }">{{ fmt.number(f.value) }}<small v-if="f.of !== undefined"> / {{ fmt.number(f.of) }}</small></span>
              <span class="tiny muted">{{ t(f.label) }}</span>
            </span>
          </span>
          <span class="open small">{{ t('platform.open') }}<AppIcon name="next" :size="12" /></span>
        </router-link>
      </div>

      <section class="card">
        <div class="card-head"><h2>{{ t('platform.attention') }}</h2></div>
        <p v-if="!data.alarms.length" class="muted">{{ t('platform.calm') }}</p>
        <ul class="attention">
          <li v-for="a in data.alarms.slice(0, 8)" :key="a.id">
            <el-tag :type="alarmTone[a.level]" disable-transitions>{{ t(`alarm.${a.level}`) }}</el-tag>
            <span class="grow">
              <span class="ink">{{ a.title }}</span>
              <router-link :to="findPath(a.device_id)" class="small">{{ a.device_name }}</router-link>
            </span>
            <span class="small muted">{{ lineOf(a.category) ? words.name(lineOf(a.category)!) : '' }}</span>
            <span class="small muted when">{{ fmt.relative(a.started_at) }}</span>
          </li>
        </ul>
      </section>
      <Totals v-if="session.can('device.read')" />
    </div>
  </AsyncState>
</template>

<style scoped>
.search {
  width: 340px;
}
.lead {
  margin-right: 6px;
}
.lines {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: var(--s-l);
}
.line {
  display: flex;
  flex-direction: column;
  gap: var(--s-l);
  position: relative;
  overflow: hidden;
  color: var(--c-ink);
  text-decoration: none;
}
.line::before {
  content: '';
  position: absolute;
  inset: 0 0 auto;
  height: 5px;
  background: var(--stripe);
}
.line:hover {
  text-decoration: none;
  box-shadow: 0 0 0 2px var(--c-primary);
}
.head {
  display: flex;
  align-items: center;
  gap: var(--s-m);
}
.head > span:last-child {
  display: flex;
  flex-direction: column;
}
.head strong {
  font-size: 17px;
}
.figures {
  display: flex;
  gap: var(--s-xl);
}
.figures > span {
  display: flex;
  flex: 1;
  flex-direction: column;
}
.figure {
  font-size: 26px;
  line-height: 34px;
  font-weight: 700;
}
.figure small {
  font-size: 14px;
  font-weight: 500;
  color: var(--c-secondary);
}
.figure.alert {
  color: var(--c-alert-text);
}
.open {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-top: auto;
  color: var(--c-primary-text);
}
.attention {
  margin: 0;
  padding: 0;
  list-style: none;
}
.attention li {
  display: flex;
  align-items: center;
  gap: var(--s-m);
  padding: var(--s-s) 0;
}
.attention li + li {
  border-top: 1px solid var(--c-hairline);
}
.grow {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}
.ink {
  color: var(--c-ink);
}
.when {
  min-width: 96px;
  text-align: right;
}
.welcome {
  padding: 40px;
}
.welcome > p {
  max-width: 620px;
}
.welcome ol {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: var(--s-l);
  margin: var(--s-xl) 0;
  padding: 0;
  list-style: none;
}
.welcome li {
  display: flex;
  flex-direction: column;
  gap: var(--s-xxs);
  padding: var(--s-l);
  border: 1px solid var(--c-hairline);
  border-radius: var(--r-banner);
}
.n {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  color: var(--c-on-primary);
  background: var(--c-primary);
  font-weight: 700;
}
</style>
