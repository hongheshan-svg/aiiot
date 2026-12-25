<script setup lang="ts">
// Says what the visitor is looking at on a line without a module of its own.
import { useI18n } from 'vue-i18n'
import AppIcon from './AppIcon.vue'

const { t } = useI18n()
</script>

<template>
  <p class="notice">
    <span class="badge"><AppIcon name="grid" :size="14" />{{ t('ws.generic.badge') }}</span>
    <span>{{ t('ws.generic.explain') }}</span>
  </p>
</template>

<style scoped>
.notice {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--s-s);
  margin: calc(-1 * var(--s-xs)) 0 var(--s-l);
  padding: var(--s-xs) var(--s-m);
  border: 1.5px dashed var(--c-faint);
  border-radius: var(--r-banner);
}
.badge {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-weight: 600;
  color: var(--c-ink);
}
</style>
