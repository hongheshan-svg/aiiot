<script setup lang="ts">
defineProps<{ title: string; subtitle?: string }>()
</script>

<template>
  <header class="page-head">
    <slot name="lead" />
    <div class="titles">
      <slot name="crumbs" />
      <h1 class="title">{{ title }}</h1>
      <p v-if="subtitle" class="muted">{{ subtitle }}</p>
    </div>
    <div class="row actions"><slot /></div>
  </header>
</template>

<style scoped>
.page-head {
  display: flex;
  align-items: flex-end;
  gap: var(--s-m);
  margin-bottom: var(--s-l);
}
.titles {
  flex: 1;
  min-width: 0;
}
.title {
  overflow-wrap: anywhere;
}
p {
  margin: var(--s-xxs) 0 0;
}
.actions {
  justify-content: flex-end;
}
</style>
