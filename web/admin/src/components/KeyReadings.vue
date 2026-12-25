<script setup lang="ts">
// The key values of a device, each shown the way its presentation says.
import { useI18n } from 'vue-i18n'
import type { PropertyReport } from '@/api/types'
import type { ShownProperty } from '@/derive/model'
import { formatValue } from '@/lib/values'
import GaugeDial from './GaugeDial.vue'
import QualityTag from './QualityTag.vue'

const props = defineProps<{ properties: ShownProperty[]; values: Record<string, PropertyReport> }>()
const { t, locale } = useI18n()
const value = (id: string) => props.values[id]
const numberOf = (id: string) => {
  const found = value(id)?.value
  return typeof found === 'number' && value(id)?.quality !== 'bad' ? found : null
}
</script>

<template>
  <div class="readings">
    <div v-for="p in properties" :key="p.id" class="reading" :class="{ bad: value(p.id)?.quality === 'bad' }">
      <GaugeDial v-if="p.widget === 'gauge'" :value="numberOf(p.id)" :min="p.min!" :max="p.max!" :unit="p.unit" :label="p.name" />
      <template v-else>
        <strong class="num">{{ formatValue(value(p.id), p, locale, [t('common.on'), t('common.off')]) }}</strong>
        <span class="small muted">{{ p.name }}</span>
      </template>
      <QualityTag v-if="value(p.id) && value(p.id)!.quality !== 'good'" :quality="value(p.id)!.quality" />
    </div>
  </div>
</template>

<style scoped>
.readings {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: var(--s-l) var(--s-xxl);
}
.reading {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
}
strong {
  font-size: 30px;
  line-height: 40px;
  color: var(--c-ink);
}
.bad strong {
  color: var(--c-alert-text);
}
</style>
