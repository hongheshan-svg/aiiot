<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { PropertyReport } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import ChartBox, { type ChartTheme } from '@/components/ChartBox.vue'
import QualityTag from '@/components/QualityTag.vue'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { formatValue } from '@/lib/values'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const { t, locale } = useI18n()
const fmt = useFormat()

const numeric = props.product.thing_model.properties.filter((p) => p.type === 'int' || p.type === 'float')
const selected = ref(numeric[0]?.id ?? '')
const hours = ref(24)
const latest = useAsync(() => api.devices.properties(props.device.id))
const history = useAsync(() => api.devices.history(props.device.id, selected.value, hours.value), [selected, hours])

const spec = computed(() => numeric.find((p) => p.id === selected.value))
const bool = computed<[string, string]>(() => [t('common.on'), t('common.off')])
const report = (id: string): PropertyReport | undefined => latest.data.value?.find((r) => r.property_id === id)

const clock = (iso: string) =>
  new Intl.DateTimeFormat(locale.value, hours.value > 24 ? { month: 'numeric', day: 'numeric', hour: '2-digit' } : { hour: '2-digit', minute: '2-digit' }).format(new Date(iso))

const option = computed(() => {
  const samples = history.data.value ?? []
  const name = spec.value?.name ?? ''
  const doubtful = t('quality.uncertain')
  return (theme: ChartTheme) => ({
    legend: {},
    tooltip: { trigger: 'axis' },
    xAxis: { type: 'category', boundaryGap: false, data: samples.map((s) => clock(s.time)) },
    yAxis: { type: 'value', scale: true },
    series: [
      // A gap in the line is missing or bad data; it is never drawn as zero.
      { name, type: 'line', showSymbol: false, connectNulls: false, lineStyle: { width: 2 }, data: samples.map((s) => (s.quality === 'bad' ? null : s.value)) },
      { name: doubtful, type: 'scatter', symbol: 'diamond', symbolSize: 10, itemStyle: { color: theme.warning, borderColor: theme.surface, borderWidth: 1 }, data: samples.map((s) => (s.quality === 'uncertain' ? s.value : null)) },
    ],
  })
})
</script>

<template>
  <div class="stack">
    <AsyncState :loading="latest.loading.value" :error="latest.error.value" :empty="!latest.data.value?.length" :empty-text="t('data.never')" @retry="latest.reload">
      <div class="tiles">
        <button
          v-for="p in product.thing_model.properties"
          :key="p.id"
          type="button"
          class="card tile"
          :class="{ on: p.id === selected, bad: report(p.id)?.quality === 'bad' }"
          :disabled="p.type !== 'int' && p.type !== 'float'"
          @click="selected = p.id"
        >
          <span class="small muted">{{ p.name }}</span>
          <strong class="num">{{ formatValue(report(p.id), p, locale, bool) }}</strong>
          <span class="row">
            <QualityTag v-if="report(p.id)" :quality="report(p.id)!.quality" />
            <el-tag v-if="report(p.id)?.backfill" type="info" size="small">{{ t('data.backfilled') }}</el-tag>
          </span>
          <span class="tiny muted">{{ report(p.id) ? fmt.relative(report(p.id)!.device_time) : t('data.never') }}</span>
        </button>
      </div>
    </AsyncState>

    <section v-if="numeric.length" class="card">
      <div class="card-head row">
        <h2>{{ t('data.history') }}</h2>
        <div class="row">
          <el-select v-model="selected" class="prop" :aria-label="t('data.property')">
            <el-option v-for="p in numeric" :key="p.id" :value="p.id" :label="p.unit ? `${p.name} (${p.unit})` : p.name" />
          </el-select>
          <el-radio-group v-model="hours" :aria-label="t('data.range')">
            <el-radio-button :value="1">{{ t('data.hour') }}</el-radio-button>
            <el-radio-button :value="24">{{ t('data.day') }}</el-radio-button>
            <el-radio-button :value="168">{{ t('data.week') }}</el-radio-button>
          </el-radio-group>
        </div>
      </div>
      <AsyncState :loading="history.loading.value" :error="history.error.value" :empty="!history.data.value?.length" :empty-text="t('data.noHistory')" @retry="history.reload">
        <ChartBox :option="option" :label="spec?.name ?? ''" :height="300" />
        <p class="small muted">{{ t('data.gapNote') }}</p>
        <details class="small">
          <summary class="muted">{{ t('common.showTable') }}</summary>
          <el-table :data="[...(history.data.value ?? [])].reverse()" max-height="260" size="small">
            <el-table-column :label="t('data.time')"><template #default="{ row }">{{ fmt.dateTime(row.time) }}</template></el-table-column>
            <el-table-column :label="spec?.name"><template #default="{ row }">{{ row.value === null ? '—' : fmt.number(row.value) }}</template></el-table-column>
            <el-table-column :label="t('data.quality')"><template #default="{ row }"><QualityTag :quality="row.quality" /></template></el-table-column>
          </el-table>
        </details>
      </AsyncState>
    </section>
  </div>
</template>

<style scoped>
.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: var(--s-m);
}
.tile {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--s-xxs);
  padding: var(--s-ml) var(--s-l);
  border: 1.5px solid transparent;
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
.prop {
  width: 240px;
}
summary {
  cursor: pointer;
}
</style>
