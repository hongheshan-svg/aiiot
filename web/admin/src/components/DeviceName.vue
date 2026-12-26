<script setup lang="ts">
// The first cell of a list: what leads, the name as a link, the serial number.
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import type { Device } from '@/api/types'
import { devicePath } from '@/lib/paths'

/** `binding` marks a device that an app user is bound to; `behind` also says how many devices are behind a gateway and how many of them answer. */
defineProps<{ device: Device; behind?: boolean; binding?: boolean }>()
const { t } = useI18n()
const route = useRoute()
</script>

<template>
  <span class="name">
    <slot />
    <span class="text">
      <router-link v-if="route.params.line && device.id !== 'preview'" :to="devicePath(String(route.params.line), device.id)" class="ellipsis" :title="device.name" @click.stop>{{ device.name }}</router-link>
      <span v-else class="ellipsis ink" :title="device.name">{{ device.name }}</span>
      <span class="tiny muted mono ellipsis">{{ device.serial_number }}</span>
      <span v-if="binding && device.bound" class="tiny muted ellipsis">{{ t('device.bound') }}</span>
      <span v-if="behind && device.child_count" class="tiny muted ellipsis">
        {{ t('device.summary.answering', { n: device.child_count, m: device.online ? (device.children_online ?? 0) : 0 }) }}
      </span>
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
