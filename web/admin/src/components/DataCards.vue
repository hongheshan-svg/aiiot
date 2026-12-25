<script setup lang="ts">
// One card per property of the thing model. Choosing a numeric one selects it
// for the chart below.
import { useI18n } from 'vue-i18n'
import type { PropertyReport, ThingProperty } from '@/api/types'
import { isNumeric } from '@/derive/model'
import { useFormat } from '@/lib/format'
import { formatValue } from '@/lib/values'
import QualityTag from './QualityTag.vue'

const props = defineProps<{ properties: ThingProperty[]; reports: PropertyReport[]; selected?: string }>()
defineEmits<{ select: [id: string] }>()
const { t, locale } = useI18n()
const fmt = useFormat()
const report = (id: string) => props.reports.find((r) => r.property_id === id)
</script>

<template>
  <div class="tiles">
    <button
      v-for="p in properties"
      :key="p.id"
      type="button"
      class="card tile"
      :class="{ on: p.id === selected, bad: report(p.id)?.quality === 'bad' }"
      :disabled="!isNumeric(p)"
      @click="$emit('select', p.id)"
    >
      <span class="small muted">{{ p.name }}</span>
      <strong class="num">{{ formatValue(report(p.id), p, locale, [t('common.on'), t('common.off')]) }}</strong>
      <span class="row">
        <QualityTag v-if="report(p.id)" :quality="report(p.id)!.quality" />
        <el-tag v-if="report(p.id)?.backfill" type="info" size="small">{{ t('data.backfilled') }}</el-tag>
      </span>
      <span class="tiny muted">{{ report(p.id) ? fmt.relative(report(p.id)!.device_time) : t('data.never') }}</span>
    </button>
  </div>
</template>

<style scoped>
.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: var(--s-m);
}
.tile {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--s-xxs);
  padding: var(--s-ml) var(--s-l);
  border: 1.5px solid var(--c-hairline);
  color: inherit;
  text-align: left;
  cursor: pointer;
}
.tile:disabled {
  cursor: default;
}
.tile.on {
  border-color: var(--c-primary);
}
.tile.bad {
  background: var(--c-alert-tint);
}
strong {
  font-size: 22px;
  line-height: 28px;
  color: var(--c-ink);
}
</style>
