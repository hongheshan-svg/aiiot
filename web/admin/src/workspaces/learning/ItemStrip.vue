<script setup lang="ts">
// The latest things recognised, as cards. The demo data has no photos.
import type { LearningItem } from '@/api/types'
import AppIcon from '@/components/AppIcon.vue'
import { useFormat } from '@/lib/format'

defineProps<{ items: LearningItem[] }>()
const fmt = useFormat()
</script>

<template>
  <ul>
    <li v-for="item in items" :key="item.id">
      <span class="photo" :style="{ '--hue': item.hue }" aria-hidden="true"><AppIcon name="camera" :size="22" /></span>
      <strong class="ellipsis" :title="item.title">{{ item.title }}</strong>
      <span class="tiny muted ellipsis" :title="item.foreign_word">{{ item.category }} · {{ item.foreign_word }}</span>
      <span class="tiny muted">{{ fmt.relative(item.created_at) }}</span>
    </li>
  </ul>
</template>

<style scoped>
ul {
  display: grid;
  grid-auto-columns: minmax(136px, 1fr);
  grid-auto-flow: column;
  gap: var(--s-m);
  margin: 0;
  padding: 0 0 var(--s-xxs);
  overflow-x: auto;
  list-style: none;
}
li {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
strong {
  margin-top: var(--s-xs);
  color: var(--c-ink);
}
.photo {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 82px;
  border-radius: 14px;
  color: #fff;
  background: linear-gradient(150deg, hsl(var(--hue) 55% 62%), hsl(var(--hue) 60% 40%));
}
</style>
