<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { LiveAlarm, ScreenNode } from '../model/types'

defineProps<{ node: ScreenNode; alarms: LiveAlarm[] }>()
const { t, locale } = useI18n()
const time = (ms: number) => new Intl.DateTimeFormat(locale.value, { hour: '2-digit', minute: '2-digit' }).format(ms)
</script>

<template>
  <section class="alarm-list">
    <h3 class="ellipsis">{{ node.props.title }}</h3>
    <p v-if="!alarms.length" class="muted">{{ t('scada.run.noAlarms') }}</p>
    <ul>
      <li v-for="a in alarms" :key="a.id" :class="a.level">
        <span class="level">{{ t(`scada.badge.${a.level}`) }}</span>
        <span class="ellipsis" :title="`${a.deviceName} ${a.title}`">{{ a.title }} · {{ a.deviceName }}</span>
        <span class="muted num">{{ time(a.since) }}</span>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.alarm-list {
  height: 100%;
  overflow: auto;
  padding: 10px 14px;
  background: var(--c-surface);
  border: 1px solid var(--c-hairline);
  border-radius: 12px;
}
ul {
  margin: 8px 0 0;
  padding: 0;
  list-style: none;
}
li {
  display: grid;
  grid-template-columns: max-content minmax(0, 1fr) max-content;
  gap: 8px;
  padding: 5px 0;
  border-bottom: 1px solid var(--c-hairline);
}
.level {
  padding: 0 8px;
  border-radius: 9px;
  font-size: 12px;
}
.critical .level {
  color: var(--c-alert-text);
  background: var(--c-alert-tint);
}
.warning .level {
  color: var(--c-warning);
  background: var(--c-warning-tint);
}
</style>
