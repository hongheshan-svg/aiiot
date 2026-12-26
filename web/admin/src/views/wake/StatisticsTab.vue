<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Product } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import Denied from '@/components/Denied.vue'
import StatTile from '@/components/StatTile.vue'
import { COUNTS, SMALL, groupBy, silentShare, type Dimension, type Group } from '@/derive/wake'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'

const props = defineProps<{ product: Product }>()
const { t, locale } = useI18n()
const fmt = useFormat()
const session = useSession()
const read = session.can('usage.read')

/** Empty: the server's own 30 days, in the tenant's time zone. */
const range = ref<[string, string] | null>(null)
const by = ref<Dimension>('day')
const { data, loading, error, reload } = useAsync(
  async () => (read ? api.wake.statistics(props.product.id, { from: range.value?.[0], to: range.value?.[1] }) : null),
  [range],
)
const groups = computed(() => groupBy(data.value?.items ?? [], by.value))
const total = computed(() => (data.value ? silentShare(data.value.totals) : null))
const percent = (share: number) => new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 1 }).format(share)
const label = (key: string) =>
  by.value === 'sensitivity' && key ? t(`wk.settings.levels.${key}`) : key || t('wk.stats.unknown')
const shareOf = (row: Group) => silentShare(row)
</script>

<template>
  <Denied v-if="!read" />
  <div v-else class="stack">
    <div class="row wrap">
      <el-date-picker
        v-model="range" type="daterange" value-format="YYYY-MM-DD" :start-placeholder="t('wk.stats.from')" :end-placeholder="t('wk.stats.to')"
        :aria-label="t('wk.stats.range')" class="range"
      />
      <span v-if="data" class="muted small">{{ data.from }} – {{ data.to }}</span>
    </div>
    <AsyncState :loading="loading && !data" :error="error" :empty="!data?.items.length" :empty-text="t('wk.stats.empty')" :class="{ card: !data?.items.length }" @retry="reload">
      <div v-if="data" class="stack">
        <div class="tiles">
          <StatTile v-for="name in COUNTS" :key="name" :label="t(`wk.stats.${name}`)" :value="fmt.number(data.totals[name])" />
        </div>
        <section class="card">
          <div class="card-head wrap">
            <h2>{{ t('wk.stats.share') }}</h2>
            <el-tag v-if="total && total.of < SMALL" type="warning" disable-transitions>{{ t('wk.stats.small') }}</el-tag>
          </div>
          <p class="big num">{{ total ? `≈ ${percent(total.share)}` : '—' }}</p>
          <p v-if="total" class="small muted">{{ t('wk.stats.shareOf', { n: total.of }) }}<template v-if="total.of < SMALL"> · {{ t('wk.stats.smallHint', { n: SMALL }) }}</template></p>
          <p class="small">{{ t('wk.stats.meaning') }}</p>
        </section>
        <section class="card">
          <div class="card-head wrap">
            <el-radio-group v-model="by" size="small" :aria-label="t('wk.stats.by')">
              <el-radio-button v-for="d in ['day', 'model_version', 'firmware_version', 'sensitivity']" :key="d" :value="d">{{ t(`wk.stats.dimensions.${d}`) }}</el-radio-button>
            </el-radio-group>
          </div>
          <el-table :data="groups" row-key="key">
            <el-table-column :label="t(`wk.stats.dimensions.${by}`)" min-width="130">
              <template #default="{ row }">{{ row.wakes === undefined ? '' : label(row.key) }}</template>
            </el-table-column>
            <el-table-column v-for="name in COUNTS" :key="name" :label="t(`wk.stats.${name}`)" :prop="name" min-width="110" align="right" />
            <el-table-column :label="t('wk.stats.share')" min-width="150" align="right">
              <template #default="{ row }">
                <template v-if="row.wakes !== undefined && shareOf(row as Group)">
                  <span class="num">≈ {{ percent(shareOf(row as Group)!.share) }}</span>
                  <el-tag v-if="shareOf(row as Group)!.of < SMALL" class="gap" size="small" type="warning" disable-transitions>{{ t('wk.stats.small') }}</el-tag>
                </template>
                <span v-else>—</span>
              </template>
            </el-table-column>
          </el-table>
          <p class="muted small">{{ t('wk.stats.smallHint', { n: SMALL }) }}</p>
        </section>
      </div>
    </AsyncState>
  </div>
</template>

<style scoped>
.wrap {
  flex-wrap: wrap;
  gap: var(--s-s);
  align-items: center;
}
.range {
  max-width: 320px;
}
.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(130px, 1fr));
  gap: var(--s-m);
}
.big {
  margin: 0;
  font-size: 30px;
  font-weight: 600;
}
.gap {
  margin-left: var(--s-xs);
}
</style>
