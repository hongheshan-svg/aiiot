<script setup lang="ts">
import AppIcon from './AppIcon.vue'

// The tenant's logo, or the app's placeholder mark while there is none.
defineProps<{ name: string; url?: string | null; size: number }>()
</script>

<template>
  <span class="mark" role="img" :aria-label="name" :style="{ width: `${size}px`, height: `${size}px`, borderRadius: `${(size * 22) / 72}px` }">
    <img v-if="url" :src="url" alt="" />
    <AppIcon v-else name="sparkle" :size="Math.round(size * 0.53)" />
  </span>
</template>

<style scoped>
.mark {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  color: var(--c-on-primary);
  background: var(--logo-gradient);
}
img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
</style>
