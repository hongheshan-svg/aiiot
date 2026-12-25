<script setup lang="ts">
// Characters have no pictures in the demo data: a coloured initial stands in.
defineProps<{ name: string; hue: number; size?: number; url?: string }>()
</script>

<template>
  <span class="avatar" aria-hidden="true" :style="{ '--hue': hue, width: `${size ?? 34}px`, height: `${size ?? 34}px`, fontSize: `${(size ?? 34) * 0.42}px` }">
    <img v-if="url" :src="url" alt="" />
    <template v-else>{{ name.slice(0, 1) }}</template>
  </span>
</template>

<style scoped>
.avatar {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  border-radius: 50%;
  font-weight: 700;
  color: #fff;
  background: linear-gradient(150deg, hsl(var(--hue) 62% 50%), hsl(var(--hue) 68% 36%));
}
img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
</style>
