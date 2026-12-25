<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import type { Device, Product, PropertyReport } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import LineBadge from '@/components/LineBadge.vue'
import OnlineMark from '@/components/OnlineMark.vue'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { devicePath } from '@/lib/paths'
import { formatValue } from '@/lib/values'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const { t, locale } = useI18n()
const fmt = useFormat()
const router = useRouter()
const route = useRoute()
const path = (id: string) => devicePath(String(route.params.line), id)

const { data, loading, error, reload } = useAsync(async () => {
  const [page, products] = await Promise.all([api.devices.list({ parent_id: props.device.id, limit: 100 }), api.products.list()])
  const reports = await Promise.all(page.items.map((d) => api.devices.properties(d.id)))
  return page.items.map((device, i) => ({
    device,
    product: products.find((p) => p.id === device.product_id) as Product,
    reports: reports[i] as PropertyReport[],
  }))
})

type Row = { device: Device; product: Product; reports: PropertyReport[] }

function readings(row: Row) {
  return row.product.thing_model.properties.slice(0, 3).map((p) => {
    const report = row.reports.find((r) => r.property_id === p.id)
    return { id: p.id, name: p.name, quality: report?.quality, text: formatValue(report, p, locale.value, [t('common.on'), t('common.off')]) }
  })
}
const open = (row: { device: Device }) => router.push(path(row.device.id))
</script>

<template>
  <section class="card">
    <p class="small muted">{{ t('sub.note') }}</p>
    <AsyncState :loading="loading" :error="error" :empty="!data?.length" :empty-text="t('sub.none')" @retry="reload">
      <el-table :data="data" @row-click="open">
        <el-table-column :label="t('device.busAddress')" width="90">
          <template #default="{ row }"><span class="num">{{ row.device.address }}</span></template>
        </el-table-column>
        <el-table-column :label="t('device.name')" min-width="220">
          <template #default="{ row }">
            <div class="name">
              <LineBadge icon="gauge" tone="green" />
              <div>
                <router-link :to="path(row.device.id)" @click.stop>{{ row.device.name }}</router-link>
                <div class="tiny muted">{{ row.product.name }}</div>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="t('sub.answering')" min-width="120">
          <template #default="{ row }"><OnlineMark :device="row.device" /></template>
        </el-table-column>
        <el-table-column :label="t('sub.readings')" min-width="300">
          <template #default="{ row }">
            <div class="readings">
              <span v-for="r in readings(row as Row)" :key="r.id" :class="r.quality" :title="r.quality ? t(`quality.${r.quality}`) : ''">
                <span class="tiny muted">{{ r.name }}</span>
                <span class="num">{{ r.text }}<template v-if="r.quality && r.quality !== 'good'"> · {{ t(`quality.${r.quality}`) }}</template></span>
              </span>
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="t('device.lastSeen')" min-width="120">
          <template #default="{ row }">{{ fmt.relative(row.device.last_seen_at) }}</template>
        </el-table-column>
      </el-table>
    </AsyncState>
  </section>
</template>

<style scoped>
p {
  margin-top: 0;
}
.name {
  display: flex;
  align-items: center;
  gap: var(--s-s);
}
.readings {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-xxs) var(--s-l);
}
.readings > span {
  display: flex;
  flex-direction: column;
}
.bad .num {
  color: var(--c-alert-text);
}
.uncertain .num {
  color: var(--c-warning);
}
:deep(.el-table__row) {
  cursor: pointer;
}
</style>
