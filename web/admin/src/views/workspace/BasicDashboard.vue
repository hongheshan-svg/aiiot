<script setup lang="ts">
// The figures that can be counted from the lists the API gives. Anything beyond
// them waits for the server.
import { useI18n } from 'vue-i18n'
import type { Alarm, LineMetrics } from '@/api/types'
import NotAvailable from '@/components/NotAvailable.vue'
import { alarmTone } from '@/lib/alarms'
import { useFormat } from '@/lib/format'
import { devicePath } from '@/lib/paths'
import type { Line } from '@/workspaces/types'

defineProps<{ line: Line; metrics: LineMetrics; alarms: Alarm[] }>()
const { t } = useI18n()
const fmt = useFormat()
const figures = [
  { key: 'total', label: 'dashboard.total' },
  { key: 'online', label: 'dashboard.online' },
  { key: 'alarms', label: 'dashboard.alarms' },
  { key: 'alarms_critical', label: 'dashboard.critical' },
]
</script>

<template>
  <div class="stack">
    <div class="figures">
      <section v-for="f in figures" :key="f.key" class="card">
        <span class="value num">{{ fmt.number(metrics.values[f.key] ?? 0) }}</span>
        <span class="small muted">{{ t(f.label) }}</span>
      </section>
    </div>
    <section class="card">
      <div class="card-head"><h2>{{ t('dashboard.latest') }}</h2></div>
      <p v-if="!alarms.length" class="muted">{{ t('alarms.none') }}</p>
      <ul v-else>
        <li v-for="a in alarms.slice(0, 8)" :key="a.id" class="row">
          <el-tag :type="alarmTone[a.level]" disable-transitions>{{ t(`alarm.${a.level}`) }}</el-tag>
          <span>{{ a.title }}</span>
          <router-link :to="devicePath(line.id, a.device_id)">{{ a.device_name }}</router-link>
          <span class="spacer" />
          <span class="small muted">{{ fmt.relative(a.started_at) }}</span>
        </li>
      </ul>
    </section>
    <NotAvailable />
  </div>
</template>

<style scoped>
.figures {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: var(--s-l);
}
.figures .card {
  display: flex;
  flex-direction: column;
}
.value {
  color: var(--c-ink);
  font-size: 30px;
  line-height: 38px;
  font-weight: 700;
}
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  gap: var(--s-m);
  padding: var(--s-s) 0;
}
li + li {
  border-top: 1px solid var(--c-hairline);
}
</style>
