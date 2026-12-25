<script setup lang="ts">
// Talking, idle or offline: three words and three shapes.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ talking?: boolean; online: boolean }>()
const { t } = useI18n()
const state = computed(() => (props.online ? (props.talking ? 'talking' : 'idle') : 'offline'))
</script>

<template>
  <span class="state" :class="state">
    <span v-if="state === 'talking'" class="wave" aria-hidden="true"><i /><i /><i /></span>
    <span v-else class="dot" aria-hidden="true" />
    {{ t(`ws.toys.state.${state}`) }}
  </span>
</template>

<style scoped>
.state {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}
.talking {
  color: var(--c-primary-text);
  font-weight: 600;
}
.idle {
  color: var(--c-success);
}
.offline {
  color: var(--c-secondary);
}
.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--c-success);
}
.offline .dot {
  border: 1.5px solid var(--c-muted);
  background: transparent;
}
.wave {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  height: 12px;
}
.wave i {
  width: 3px;
  height: 6px;
  border-radius: 2px;
  background: currentColor;
  animation: wave 0.9s ease-in-out infinite;
}
.wave i:nth-child(2) {
  height: 12px;
  animation-delay: 0.15s;
}
.wave i:nth-child(3) {
  animation-delay: 0.3s;
}
@keyframes wave {
  50% {
    transform: scaleY(0.45);
  }
}
@media (prefers-reduced-motion: reduce) {
  .wave i {
    animation: none;
  }
}
</style>
