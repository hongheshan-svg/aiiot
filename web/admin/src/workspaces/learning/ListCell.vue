<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import BatteryMark from '@/components/BatteryMark.vue'
import DeviceName from '@/components/DeviceName.vue'
import LineBadge from '@/components/LineBadge.vue'
import { useFormat } from '@/lib/format'
import type { ListRow } from '../types'

const props = defineProps<{ column: string; row: ListRow }>()
const { t } = useI18n()
const fmt = useFormat()
const minutes = computed(() => props.row.summary?.learning_minutes_today ?? 0)
const latest = computed(() => props.row.summary?.recent_items?.[0])
</script>

<template>
  <DeviceName v-if="column === 'device'" :device="row.device!">
    <LineBadge icon="camera" tone="purple" />
  </DeviceName>
  <span v-else-if="column === 'owner'" class="num" :class="{ muted: !row.device!.owner_label && !row.device!.bound }">{{ row.device!.owner_label || t(row.device!.bound ? 'ws.learning.list.bound' : 'ws.learning.list.unbound') }}</span>
  <span v-else-if="column === 'today'" class="today">
    <span class="track" aria-hidden="true"><i :style="{ width: `${Math.min(100, (minutes / 60) * 100)}%` }" /></span>
    <span class="num">{{ t('ws.learning.list.minutes', { n: minutes }) }}</span>
  </span>
  <span v-else-if="column === 'items'" class="num">{{ t('ws.learning.list.count', { n: row.summary?.items_total ?? 0 }) }}</span>
  <span v-else-if="column === 'latest' && latest" class="latest">
    <i :style="{ '--hue': latest.hue }" aria-hidden="true" />{{ latest.title }}
  </span>
  <span v-else-if="column === 'used'">{{ fmt.relative(row.device!.last_seen_at) }}</span>
  <BatteryMark v-else-if="column === 'battery'" :value="row.summary?.values.battery?.value" />
</template>

<style scoped>
.today {
  display: inline-flex;
  align-items: center;
  gap: var(--s-xs);
  white-space: nowrap;
}
.track {
  width: 64px;
  height: 8px;
  border-radius: 4px;
  background: var(--c-round-off);
}
.track i {
  display: block;
  height: 100%;
  border-radius: 4px;
  background: var(--chart-4);
}
.latest {
  display: inline-flex;
  align-items: center;
  gap: var(--s-xs);
}
.latest i {
  flex: none;
  width: 22px;
  height: 22px;
  border-radius: 6px;
  background: linear-gradient(150deg, hsl(var(--hue) 55% 62%), hsl(var(--hue) 60% 42%));
}
</style>
