<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { Quality } from '@/api/types'
import AppIcon from './AppIcon.vue'

defineProps<{ quality: Quality }>()
const { t } = useI18n()
</script>

<template>
  <span class="quality" :class="quality">
    <AppIcon v-if="quality !== 'good'" :name="quality === 'bad' ? 'alert' : 'info'" :size="12" />
    {{ t(`quality.${quality}`) }}
  </span>
</template>

<style scoped>
.quality {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 0 8px;
  border-radius: 999px;
  font-size: 12px;
  line-height: 20px;
  white-space: nowrap;
}
.good {
  color: var(--c-success);
  background: var(--c-success-tint);
}
.uncertain {
  color: var(--c-warning);
  background: var(--c-warning-tint);
}
.bad {
  color: var(--c-alert-text);
  background: var(--c-alert-tint);
}
</style>
