<script setup lang="ts">
// Every device of every product line by name or serial number.
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import AppIcon from '@/components/AppIcon.vue'
import AsyncState from '@/components/AsyncState.vue'
import LineBadge from '@/components/LineBadge.vue'
import OnlineMark from '@/components/OnlineMark.vue'
import PageHeader from '@/components/PageHeader.vue'
import { useLineWords } from '@/lib/lines'
import { devicePath } from '@/lib/paths'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()
const words = useLineWords()
const text = ref(String(route.query.q ?? ''))

const { data, loading, error, reload } = useAsync(async () => {
  const needle = text.value.trim()
  if (!needle) return null
  const [page, products] = await Promise.all([api.devices.list({ search: needle, limit: 30 }), api.products.list()])
  return {
    total: page.total ?? page.items.length,
    rows: page.items.map((device) => {
      const product = products.find((p) => p.id === device.product_id)
      return { device, product, line: session.lines.find((l) => l.categories.includes(product?.category ?? '')) }
    }),
  }
})
let typing: ReturnType<typeof setTimeout>
watch(text, () => {
  clearTimeout(typing)
  typing = setTimeout(() => void reload(), 250)
})

type Row = NonNullable<typeof data.value>['rows'][number]
const open = (row: Row) => row.line && router.push(devicePath(row.line.id, row.device.id))
</script>

<template>
  <PageHeader :title="t('nav.search')" :subtitle="t('search.subtitle')" />
  <section class="card">
    <el-input v-model="text" size="large" clearable autofocus class="box" :placeholder="t('platform.find')" :aria-label="t('platform.find')">
      <template #prefix><AppIcon name="search" /></template>
    </el-input>
    <p v-if="!text.trim()" class="muted hint">{{ t('search.hint') }}</p>
    <AsyncState v-else :loading="loading" :error="error" :empty="!data?.rows.length" :empty-text="t('devices.noMatch')" @retry="reload">
      <el-table :data="data?.rows" @row-click="open">
        <el-table-column :label="t('list.name')" min-width="240">
          <template #default="{ row }">
            <router-link v-if="row.line" :to="devicePath(row.line.id, row.device.id)" @click.stop>{{ row.device.name }}</router-link>
            <div class="tiny muted mono">{{ row.device.serial_number }}</div>
          </template>
        </el-table-column>
        <el-table-column :label="t('search.line')" min-width="180">
          <template #default="{ row }">
            <span v-if="row.line" class="line"><LineBadge :icon="row.line.icon" :tone="row.line.tone" :size="24" />{{ words.name(row.line) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('device.product')" min-width="180"><template #default="{ row }">{{ row.product?.name }}</template></el-table-column>
        <el-table-column :label="t('device.presenceLabel')" min-width="120"><template #default="{ row }"><OnlineMark :device="row.device" /></template></el-table-column>
      </el-table>
      <p class="small muted">{{ t('search.shown', { n: data?.rows.length ?? 0, total: data?.total ?? 0 }) }}</p>
    </AsyncState>
  </section>
</template>

<style scoped>
.box {
  max-width: 560px;
  margin-bottom: var(--s-m);
}
.hint {
  padding: var(--s-xl) 0;
}
.line {
  display: inline-flex;
  align-items: center;
  gap: var(--s-xs);
}
:deep(.el-table__row) {
  cursor: pointer;
}
</style>
