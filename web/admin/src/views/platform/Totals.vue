<script setup lang="ts">
// The server's own totals, over every product.
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import StatTile from '@/components/StatTile.vue'
import { useFormat } from '@/lib/format'
import { useLineWords } from '@/lib/lines'
import { ALARM_REFRESH_MS, useAutoRefresh } from '@/lib/refresh'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import type { Overview } from '@/api/admin'
import '@/i18n/admin'

const { t, te } = useI18n()
const fmt = useFormat()
const session = useSession()
const words = useLineWords()
const { data, loading, error, reload, refresh } = useAsync(() => api.admin.overview())
useAutoRefresh(refresh, ALARM_REFRESH_MS * 3)

const alarms = (a: Overview['active_alarms']) => `${fmt.number(a.critical)} / ${fmt.number(a.warning)} / ${fmt.number(a.info)}`
const categoryName = (category: string) => {
  const line = session.lines.find((l) => l.categories.includes(category))
  if (!line) return category
  // A line with several categories names each of them.
  const own = `ws.${line.module.id}.category.${category}`
  return te(own) ? t(own) : words.name(line)
}
</script>

<template>
  <AsyncState :loading="loading && !data" :error="error" @retry="reload">
    <div v-if="data" class="stack">
      <h2>{{ t('adm.overview.title') }}</h2>
      <div class="tiles">
        <StatTile :label="t('adm.overview.total')" :value="fmt.number(data.devices.total)" />
        <StatTile :label="t('adm.overview.activated')" :value="fmt.number(data.devices.activated)" />
        <StatTile :label="t('adm.overview.online')" :value="fmt.number(data.devices.online)" />
        <StatTile :label="t('adm.overview.added')" :value="fmt.number(data.devices.added_last_7_days)" />
        <StatTile
          :label="t('adm.overview.alarms')" :value="fmt.number(data.active_alarms.critical + data.active_alarms.warning + data.active_alarms.info)"
          :note="`${t('adm.overview.severity')}${t('adm.textSeparator')}${alarms(data.active_alarms)}`" :alert="data.active_alarms.critical > 0"
        />
      </div>
      <div v-if="data.products.length" class="grid grid-2">
        <section class="card">
          <div class="card-head"><h3>{{ t('adm.overview.byCategory') }}</h3></div>
          <el-table :data="data.categories">
            <el-table-column :label="t('adm.overview.category')" min-width="120">
              <template #default="{ row }">{{ categoryName(row.category) }}</template>
            </el-table-column>
            <el-table-column :label="t('adm.overview.total')" min-width="90">
              <template #default="{ row }">{{ fmt.number(row.devices.total) }}</template>
            </el-table-column>
            <el-table-column :label="t('adm.overview.online')" min-width="90">
              <template #default="{ row }">{{ fmt.number(row.devices.online) }}</template>
            </el-table-column>
            <el-table-column :label="t('adm.overview.severity')" min-width="140">
              <template #default="{ row }">{{ alarms(row.active_alarms) }}</template>
            </el-table-column>
          </el-table>
        </section>
        <section class="card">
          <div class="card-head"><h3>{{ t('adm.overview.byProduct') }}</h3></div>
          <el-table :data="data.products" max-height="320">
            <el-table-column :label="t('adm.overview.product')" min-width="140" prop="name" />
            <el-table-column :label="t('adm.overview.total')" min-width="90">
              <template #default="{ row }">{{ fmt.number(row.devices.total) }}</template>
            </el-table-column>
            <el-table-column :label="t('adm.overview.online')" min-width="90">
              <template #default="{ row }">{{ fmt.number(row.devices.online) }}</template>
            </el-table-column>
            <el-table-column :label="t('adm.overview.severity')" min-width="140">
              <template #default="{ row }">{{ alarms(row.active_alarms) }}</template>
            </el-table-column>
          </el-table>
        </section>
      </div>
    </div>
  </AsyncState>
</template>

<style scoped>
.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(180px, 1fr));
  gap: var(--s-l);
}
</style>
