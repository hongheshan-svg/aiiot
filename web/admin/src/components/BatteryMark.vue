<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ value: unknown }>()
const { t } = useI18n()
const level = computed(() => (typeof props.value === 'number' ? Math.round(props.value) : null))
const low = computed(() => level.value !== null && level.value < 20)
</script>

<template>
  <span v-if="level === null" class="muted">—</span>
  <span v-else class="battery num" :class="{ low }" :title="low ? t('common.lowBattery') : undefined">
    <span class="cell"><i :style="{ width: `${Math.max(6, level)}%` }" /></span>
    {{ level }}%<span v-if="low" class="mark" :aria-label="t('common.lowBattery')">!</span>
  </span>
</template>

<style scoped>
.battery {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}
.cell {
  width: 24px;
  height: 11px;
  padding: 1.5px;
  border: 1.5px solid var(--c-muted);
  border-radius: 3px;
}
.cell i {
  display: block;
  height: 100%;
  border-radius: 1px;
  background: var(--c-success);
}
.low {
  color: var(--c-alert-text);
  font-weight: 600;
}
.low .cell {
  border-color: var(--c-alert-text);
}
.low .cell i {
  background: var(--c-alert-text);
}
</style>
