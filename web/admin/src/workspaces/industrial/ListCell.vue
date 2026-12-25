<script setup lang="ts">
// Rows of the tree are sites, gateways and instruments; each column says what
// it can about the kind it is on.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AppIcon from '@/components/AppIcon.vue'
import DeviceName from '@/components/DeviceName.vue'
import LineBadge from '@/components/LineBadge.vue'
import OnlineMark from '@/components/OnlineMark.vue'
import { useFormat } from '@/lib/format'
import type { ListRow } from '../types'
import { readings } from './readings'
import SignalBars from './SignalBars.vue'
import SiteState from './SiteState.vue'

const props = defineProps<{ column: string; row: ListRow }>()
const { t, locale } = useI18n()
const fmt = useFormat()
// A device standing on its own is not thereby a gateway.
const isGateway = computed(
  () => !!props.row.device && !props.row.device.parent_id && (props.row.product?.category === 'industrial_gateway' || props.row.device.child_count > 0),
)
const values = computed(() =>
  props.row.product && !isGateway.value ? readings(props.row.product, props.row.summary, locale.value, [t('common.on'), t('common.off')]) : [],
)
const age = computed(() => values.value.find((r) => r.report)?.report?.device_time)
</script>

<template>
  <template v-if="column === 'name'">
    <span v-if="row.site" class="site">
      <strong class="ellipsis" :title="row.site.name">{{ row.site.name }}</strong>
      <span class="tiny muted">{{ t('ws.industrial.list.gateways', { n: row.site.gateways.length }) }}</span>
    </span>
    <DeviceName v-else :device="row.device!">
      <LineBadge :icon="isGateway ? 'wifi' : 'gauge'" :tone="isGateway ? 'orange' : 'green'" :size="isGateway ? 32 : 26" />
    </DeviceName>
  </template>
  <template v-else-if="column === 'link'">
    <SiteState v-if="row.site" :state="row.site.state" :offline="row.site.offline" :total="row.site.total" />
    <OnlineMark v-else :device="row.device!" />
  </template>
  <SignalBars v-else-if="column === 'signal' && isGateway" :value="row.summary?.values.rsrp?.value" />
  <span v-else-if="column === 'answering' && isGateway" class="num" :class="{ warn: row.summary?.instruments_answering !== row.summary?.instruments_total }">
    <AppIcon v-if="row.summary?.instruments_answering !== row.summary?.instruments_total" name="alert" :size="13" />
    {{ row.summary?.instruments_answering ?? 0 }} / {{ row.summary?.instruments_total ?? 0 }}
  </span>
  <template v-else-if="column === 'alarms' && !row.site">
    <el-tag v-if="row.summary?.active_alarms" :type="row.summary.alarm_level === 'critical' ? 'danger' : 'warning'" disable-transitions>
      {{ t(`alarm.${row.summary.alarm_level}`) }} {{ row.summary.active_alarms }}
    </el-tag>
    <span v-else class="muted">—</span>
  </template>
  <div v-else-if="column === 'readings' && values.length" class="readings">
    <span v-for="r in values" :key="r.id" :class="r.report?.quality" :title="`${r.name} · ${r.report ? t(`quality.${r.report.quality}`) : t('data.never')}`">
      <span class="tiny muted ellipsis">{{ r.name }}</span>
      <span class="num">{{ r.text }}</span>
      <span v-if="r.report && r.report.quality !== 'good'" class="tiny">{{ t(`quality.${r.report.quality}`) }}</span>
    </span>
    <span class="age tiny muted">{{ fmt.relative(age ?? null) }}</span>
  </div>
</template>

<style scoped>
.site {
  display: inline-flex;
  flex-direction: column;
  min-width: 0;
  vertical-align: middle;
}
.warn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--c-warning);
  font-weight: 600;
}
.readings {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  gap: var(--s-xxs) var(--s-s);
}
.readings > span {
  display: flex;
  flex-direction: column;
  width: 86px;
}
.readings .age {
  width: auto;
  align-self: flex-end;
  white-space: nowrap;
}
.bad {
  color: var(--c-alert-text);
}
.uncertain {
  color: var(--c-warning);
}
</style>
