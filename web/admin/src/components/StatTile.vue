<script setup lang="ts">
import type { Tone } from '@/api/types'
import LineBadge from './LineBadge.vue'

defineProps<{ label: string; value: string; of?: string; note?: string; icon?: string; tone?: Tone; alert?: boolean }>()
</script>

<template>
  <div class="card tile" :class="{ alert }">
    <LineBadge v-if="icon" :icon="icon" :tone="tone ?? 'blue'" :size="36" round />
    <div class="body">
      <span class="small muted">{{ label }}</span>
      <span class="figure num">{{ value }}<small v-if="of"> / {{ of }}</small></span>
      <span v-if="note" class="tiny muted">{{ note }}</span>
    </div>
  </div>
</template>

<style scoped>
.tile {
  display: flex;
  align-items: flex-start;
  gap: var(--s-m);
  padding: var(--s-l);
}
.body {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.figure {
  font-size: 28px;
  line-height: 36px;
  font-weight: 700;
  color: var(--c-ink);
}
.figure small {
  font-size: 15px;
  font-weight: 500;
  color: var(--c-secondary);
}
.alert .figure {
  color: var(--c-alert-text);
}
</style>
