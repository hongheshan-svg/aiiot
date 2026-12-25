<script setup lang="ts">
import { computed } from 'vue'

/** RSRP in dBm, as four bars and the number. */
const props = defineProps<{ value: unknown }>()
const dbm = computed(() => (typeof props.value === 'number' ? props.value : null))
const bars = computed(() => (dbm.value === null ? 0 : dbm.value > -80 ? 4 : dbm.value > -90 ? 3 : dbm.value > -100 ? 2 : 1))
</script>

<template>
  <span v-if="dbm === null" class="muted">—</span>
  <span v-else class="signal num">
    <span class="bars" aria-hidden="true"><i v-for="n in 4" :key="n" :class="{ on: n <= bars }" :style="{ height: `${3 + n * 3}px` }" /></span>
    {{ dbm }} dBm
  </span>
</template>

<style scoped>
.signal {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  white-space: nowrap;
}
.bars {
  display: inline-flex;
  align-items: flex-end;
  gap: 2px;
}
i {
  width: 3px;
  border-radius: 1px;
  background: var(--c-faint);
}
i.on {
  background: var(--c-ink);
}
</style>
