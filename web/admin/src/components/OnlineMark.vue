<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Device } from '@/api/types'

const props = defineProps<{ device: Device }>()
const { t } = useI18n()

// A sub-device that does not answer is not the same as an offline gateway.
const state = computed(() => {
  if (props.device.online) return { key: 'online', kind: 'on' }
  if (props.device.answering === false) return { key: 'silent', kind: 'bad' }
  if (!props.device.last_seen_at) return { key: 'never', kind: 'off' }
  return { key: 'offline', kind: 'off' }
})
</script>

<template>
  <span class="mark" :class="state.kind">
    <i />{{ t(`device.presence.${state.key}`) }}
    <el-tag v-if="device.online && device.link_encrypted === false" type="warning" size="small" disable-transitions :title="t('device.unencryptedNote')">
      {{ t('device.unencrypted') }}
    </el-tag>
  </span>
</template>

<style scoped>
.mark {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}
i {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 50%;
}
.on {
  color: var(--c-success);
}
.on i {
  background: var(--c-success);
}
.off {
  color: var(--c-secondary);
}
.off i {
  border: 1.5px solid var(--c-muted);
}
.bad {
  color: var(--c-warning);
}
.bad i {
  border-radius: 2px;
  background: var(--c-warning);
}
</style>
