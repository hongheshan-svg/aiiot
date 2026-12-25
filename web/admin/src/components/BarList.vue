<script setup lang="ts">
// Ranked bars with their labels and numbers written out, so that nothing
// depends on colour.
import { computed } from 'vue'
import { useFormat } from '@/lib/format'

const props = defineProps<{ items: { id: string; label: string; value: number; hue?: number }[]; mono?: boolean }>()
const fmt = useFormat()
const most = computed(() => Math.max(1, ...props.items.map((i) => i.value)))
</script>

<template>
  <ol class="bars">
    <li v-for="item in items" :key="item.id">
      <slot name="lead" :item="item" />
      <div class="grow">
        <div class="line">
          <span class="ellipsis" :class="{ mono }" :title="item.label">{{ item.label }}</span>
          <span class="num muted">{{ fmt.number(item.value) }}</span>
        </div>
        <div class="track"><i :style="{ width: `${(item.value / most) * 100}%` }" /></div>
      </div>
    </li>
  </ol>
</template>

<style scoped>
.bars {
  display: flex;
  flex-direction: column;
  gap: var(--s-m);
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  display: flex;
  align-items: center;
  gap: var(--s-s);
}
.grow {
  flex: 1;
  min-width: 0;
}
.line {
  display: flex;
  justify-content: space-between;
  gap: var(--s-s);
  color: var(--c-ink);
}
.track {
  height: 6px;
  margin-top: 3px;
  border-radius: 3px;
  background: var(--c-round-off);
}
.track i {
  display: block;
  height: 100%;
  border-radius: 3px;
  background: var(--chart-1);
}
</style>
