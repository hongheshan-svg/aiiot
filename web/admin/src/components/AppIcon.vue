<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{ name: string; size?: number }>(), { size: 18 })

// The app's own icons (app/assets/icons) plus a few drawn in the same style.
const files = import.meta.glob('../assets/icons/*.svg', { query: '?raw', import: 'default', eager: true })
const svg = computed(() => files[`../assets/icons/${props.name}.svg`] as string | undefined)
</script>

<template>
  <!-- eslint-disable-next-line vue/no-v-html -- bundled files only -->
  <span class="icon" aria-hidden="true" :style="{ width: `${size}px`, height: `${size}px` }" v-html="svg" />
</template>

<style scoped>
.icon {
  display: inline-flex;
  flex: none;
}
.icon :deep(svg) {
  width: 100%;
  height: 100%;
}
</style>
