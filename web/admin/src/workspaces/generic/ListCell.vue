<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import DeviceName from '@/components/DeviceName.vue'
import LineBadge from '@/components/LineBadge.vue'
import OnlineMark from '@/components/OnlineMark.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useCurrentLine } from '@/lib/lines'
import { formatValue } from '@/lib/values'
import type { ListRow } from '../types'

const props = defineProps<{ column: string; row: ListRow }>()
const { t, locale } = useI18n()
const line = useCurrentLine()
const property = computed(() => props.row.product?.thing_model.properties.find((p) => `p.${p.id}` === props.column))
const report = computed(() => (property.value ? props.row.summary?.values[property.value.id] : undefined))
</script>

<template>
  <DeviceName v-if="column === 'name'" :device="row.device!" behind binding>
    <LineBadge :icon="line?.icon ?? 'chip'" :tone="line?.tone ?? 'slate'" />
  </DeviceName>
  <OnlineMark v-else-if="column === 'presence'" :device="row.device!" />
  <StatusTag v-else-if="column === 'status'" :status="row.device!.status" />
  <span v-else-if="column === 'firmware'" class="num">{{ row.device!.firmware_version || '—' }}</span>
  <span v-else-if="property" class="num" :class="report?.quality">
    {{ formatValue(report, property, locale, [t('common.on'), t('common.off')]) }}
  </span>
</template>

<style scoped>
.bad {
  color: var(--c-alert-text);
}
.uncertain {
  color: var(--c-warning);
}
</style>
