<script setup lang="ts">
// The first cell of a list: what leads, the name as a link, the serial number.
import { useRoute } from 'vue-router'
import type { Device } from '@/api/types'
import { devicePath } from '@/lib/paths'

defineProps<{ device: Device }>()
const route = useRoute()
</script>

<template>
  <span class="name">
    <slot />
    <span class="text">
      <router-link v-if="route.params.line && device.id !== 'preview'" :to="devicePath(String(route.params.line), device.id)" class="ellipsis" :title="device.name" @click.stop>{{ device.name }}</router-link>
      <span v-else class="ellipsis ink" :title="device.name">{{ device.name }}</span>
      <span class="tiny muted mono ellipsis">{{ device.serial_number }}</span>
    </span>
  </span>
</template>

<style scoped>
.name {
  display: inline-flex;
  align-items: center;
  gap: var(--s-s);
  min-width: 0;
  max-width: 100%;
  vertical-align: middle;
}
.text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.ink {
  color: var(--c-ink);
}
</style>
