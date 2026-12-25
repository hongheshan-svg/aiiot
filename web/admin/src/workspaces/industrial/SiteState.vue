<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { SiteState } from '@/api/types'
import AppIcon from '@/components/AppIcon.vue'

defineProps<{ state: SiteState }>()
const { t } = useI18n()
</script>

<template>
  <span class="state" :class="state">
    <AppIcon :name="state === 'ok' ? 'shield' : state === 'warning' ? 'info' : 'alert'" :size="14" />
    {{ t(`ws.industrial.site.state.${state}`) }}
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
.critical {
  color: var(--c-alert-text);
}
</style>
