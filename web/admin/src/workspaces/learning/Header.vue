<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import BatteryMark from '@/components/BatteryMark.vue'
import type { HeaderProps } from '../types'
import ItemStrip from './ItemStrip.vue'

defineProps<HeaderProps>()
const { t } = useI18n()
</script>

<template>
  <div class="stack">
    <dl class="today">
      <div class="card">
        <dt>{{ t('ws.learning.header.today') }}</dt>
        <dd class="num">{{ t('ws.learning.header.minutes', { n: summary?.learning_minutes_today ?? 0 }) }}</dd>
      </div>
      <div class="card">
        <dt>{{ t('ws.learning.header.recognised') }}</dt>
        <dd class="num">{{ t('ws.learning.header.photos', { n: summary?.recognised_today ?? 0 }) }}</dd>
      </div>
      <div class="card">
        <dt>{{ t('ws.learning.header.items') }}</dt>
        <dd class="num">{{ t('ws.learning.header.count', { n: summary?.items_total ?? 0 }) }}</dd>
      </div>
      <div class="card">
        <dt>{{ t('ws.learning.header.mode') }}</dt>
        <dd>{{ summary?.mode ? t(`ws.learning.mode.${summary.mode}`) : '—' }}</dd>
      </div>
      <div class="card">
        <dt>{{ t('ws.learning.header.battery') }}</dt>
        <dd><BatteryMark :value="summary?.values.battery?.value" /></dd>
      </div>
    </dl>
    <section class="card">
      <div class="card-head"><h2>{{ t('ws.learning.header.recent') }}</h2></div>
      <ItemStrip v-if="summary?.recent_items?.length" :items="summary.recent_items" />
      <p v-else class="muted">{{ t('ws.learning.header.none') }}</p>
    </section>
  </div>
</template>

<style scoped>
.today {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: var(--s-m);
  margin: 0;
}
.today .card {
  padding: var(--s-ml) var(--s-l);
  border-top: 4px solid var(--chart-4);
}
dt {
  font-size: 13px;
  color: var(--c-secondary);
}
dd {
  margin: var(--s-xxs) 0 0;
  font-size: 18px;
  font-weight: 700;
  color: var(--c-ink);
}
</style>
