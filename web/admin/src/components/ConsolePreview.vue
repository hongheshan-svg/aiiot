<script setup lang="ts">
// What the console will make of a product: its list row, its device header, its
// tabs, data cards and control forms, drawn by the same components the real
// pages use.
import { computed, provide } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Product } from '@/api/types'
import ControlForms from '@/components/ControlForms.vue'
import DataCards from '@/components/DataCards.vue'
import LineBadge from '@/components/LineBadge.vue'
import { sampleDevice, sampleReports, sampleSummary } from '@/derive/preview'
import { lazy } from '@/lib/lazy'
import { previewLine } from '@/lib/lines'
import { panelsFor } from '@/registry/panels'
import type { Line, ListContext, ListRow } from '@/workspaces/types'

const props = defineProps<{ line: Line; product: Product }>()
const { t } = useI18n()
provide(previewLine, () => props.line)

const time = new Date().toISOString()
const device = computed(() => sampleDevice(props.product, `${props.product.name || t('preview.unnamed')} 1`, time))
const summary = computed(() => sampleSummary(props.product, { character: t('preview.character'), item: t('preview.item') }, time))
const reports = computed(() => sampleReports(props.product, time))
const row = computed<ListRow>(() => ({ id: 'preview', device: device.value, product: props.product, summary: summary.value }))
const context = computed<ListContext>(() => ({
  line: props.line, products: [props.product], agents: [], groups: [], metrics: undefined, t: (key, named) => t(key, named ?? {}),
}))
const definition = computed(() => props.line.module.list)
const columns = computed(() => definition.value.columns(context.value))
const header = computed(() => lazy(props.line.module.header(props.product.category)))
const tabs = computed(() => panelsFor({ product: props.product, device: device.value }))
const controllable = computed(() => props.product.thing_model.services.length || props.product.thing_model.properties.some((p) => p.access === 'rw'))
/** Changing the model draws the header again from the new sample. */
const version = computed(() => JSON.stringify([props.product.thing_model, props.product.presentation]))
</script>

<template>
  <div class="preview">
    <p class="title"><LineBadge :icon="line.icon" :tone="line.tone" :size="24" /><strong>{{ t('preview.title') }}</strong><span class="tiny muted">{{ t('preview.note') }}</span></p>

    <h3>{{ t('preview.list') }}</h3>
    <div class="scroll">
      <el-table :data="[row]" row-key="id" size="small" class="card flat">
        <el-table-column v-for="c in columns" :key="c.id" :label="c.literal ? c.label : t(c.label)" :min-width="Math.min(c.minWidth, 150)">
          <template #default="scope">
            <component :is="definition.cell" :column="c.id" :row="scope.row" />
          </template>
        </el-table-column>
      </el-table>
    </div>

    <h3>{{ t('preview.header') }}</h3>
    <component :is="header" :key="version" :device="device" :product="product" :summary="summary" :parent="null" :children="[]" preview />

    <h3>{{ t('preview.tabs') }}</h3>
    <ul class="tabs">
      <li v-for="tab in tabs" :key="tab.id">{{ t(`panels.${tab.id}`) }}</li>
    </ul>

    <h3>{{ t('preview.data') }}</h3>
    <DataCards v-if="reports.length" :properties="product.thing_model.properties" :reports="reports" />
    <p v-else class="muted small">{{ t('preview.noProperties') }}</p>

    <h3>{{ t('preview.control') }}</h3>
    <ControlForms v-if="controllable" :key="version" :model="product.thing_model" :reports="reports" :device="device.name" disabled />
    <p v-else class="muted small">{{ t('preview.noControl') }}</p>
  </div>
</template>

<style scoped>
.preview {
  min-width: 0;
  padding: var(--s-l);
  border: 1.5px dashed var(--c-faint);
  border-radius: var(--r-card);
}
.title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--s-xs);
  margin: 0;
  color: var(--c-ink);
}
h3 {
  margin: var(--s-l) 0 var(--s-xs);
}
.scroll {
  overflow-x: auto;
}
.flat {
  padding: var(--s-xs) var(--s-s);
}
.tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.tabs li {
  padding: 2px var(--s-m);
  border: 1px solid var(--c-hairline);
  border-radius: 999px;
  background: var(--c-surface);
}
/* The preview is narrow: paired cards stack and padding shrinks. */
.preview :deep(.grid-2),
.preview :deep(.instrument) {
  grid-template-columns: minmax(0, 1fr);
}
.preview :deep(.card) {
  padding: var(--s-m) var(--s-l);
}
.preview :deep(.line) {
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto;
}
.preview :deep(.topology) {
  flex-direction: column;
}
</style>
