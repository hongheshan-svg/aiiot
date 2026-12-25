<script setup lang="ts">
import { computed } from 'vue'
import { categoryLook } from '@/registry/categories'
import AppIcon from './AppIcon.vue'

const props = withDefaults(defineProps<{ category: string; size?: number }>(), { size: 32 })
const look = computed(() => categoryLook(props.category))
</script>

<template>
  <span class="circle" :style="{ width: `${size}px`, height: `${size}px`, background: `var(--tone-${look.tone})` }">
    <AppIcon :name="look.icon" :size="Math.round(size * 0.55)" />
  </span>
</template>

<style scoped>
.circle {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  border-radius: 50%;
  color: #fff;
}
</style>
