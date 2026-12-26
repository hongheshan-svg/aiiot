<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { SiteState } from '@/api/types'
import AppIcon from '@/components/AppIcon.vue'

defineProps<{ state: SiteState; offline?: number; total?: number }>()
const { t } = useI18n()
</script>

<template>
  <span class="state" :class="state">
    <AppIcon :name="state === 'ok' ? 'shield' : state === 'warning' || state === 'never' ? 'info' : 'alert'" :size="14" />
    {{ t(`ws.industrial.site.state.${state}`, { n: offline, m: total }) }}
  </span>
</template>

<style scoped>
.state {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-weight: 600;
  white-space: nowrap;
}
.ok {
  color: var(--c-success);
}
.warning {
  color: var(--c-warning);
}
.never {
  color: var(--c-secondary);
}
.offline,
.critical {
  color: var(--c-alert-text);
}
</style>
