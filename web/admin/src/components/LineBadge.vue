<script setup lang="ts">
import type { Tone } from '@/api/types'
import AppIcon from './AppIcon.vue'

withDefaults(defineProps<{ icon: string; tone: Tone; size?: number; round?: boolean }>(), { size: 32 })
</script>

<template>
  <span class="badge" :style="{ width: `${size}px`, height: `${size}px`, borderRadius: round ? '50%' : `${size * 0.3}px`, background: `var(--tone-${tone})` }">
    <AppIcon :name="icon" :size="Math.round(size * 0.55)" />
  </span>
</template>

<style scoped>
.badge {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  color: #fff;
}
</style>
