<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api } from '@/api'
import type { Product } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import CategoryIcon from '@/components/CategoryIcon.vue'
import PageHeader from '@/components/PageHeader.vue'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { categoryKey } from '@/registry/categories'

const { t } = useI18n()
const fmt = useFormat()
const router = useRouter()
const { data, loading, error, reload } = useAsync(() => api.products.list())
</script>

<template>
  <PageHeader :title="t('nav.products')" :subtitle="t('product.subtitle')" />
  <section class="card">
    <AsyncState :loading="loading" :error="error" :empty="!data?.length" :empty-text="t('product.none')" :rows="6" @retry="reload">
      <el-table :data="data" @row-click="(row: Product) => router.push(`/products/${row.id}`)">
        <el-table-column :label="t('product.name')" min-width="260">
          <template #default="{ row }">
            <div class="name">
              <CategoryIcon :category="row.category" />
              <div class="text">
                <router-link :to="`/products/${row.id}`" @click.stop>{{ row.name }}</router-link>
                <div class="tiny muted mono">{{ row.key }}</div>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="t('product.category')" min-width="130">
          <template #default="{ row }">{{ t(`category.${categoryKey(row.category)}`) }}</template>
        </el-table-column>
        <el-table-column :label="t('product.protocol')" min-width="120">
          <template #default="{ row }"><span class="mono">{{ row.protocol }}</span></template>
        </el-table-column>
        <el-table-column :label="t('product.capabilities')" min-width="220">
          <template #default="{ row }">
            <div class="row">
              <el-tag v-for="c in row.capabilities" :key="c" type="info" disable-transitions>{{ t(`capability.${c}`) }}</el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="t('product.provisioning')" min-width="130">
          <template #default="{ row }">{{ t(`provisioning.${row.provisioning}`) }}</template>
        </el-table-column>
        <el-table-column :label="t('product.devices')" width="100" align="right">
          <template #default="{ row }">
            <router-link :to="{ path: '/devices', query: { product: row.id } }" class="num" @click.stop>{{ fmt.number(row.device_count) }}</router-link>
          </template>
        </el-table-column>
      </el-table>
    </AsyncState>
  </section>
</template>

<style scoped>
.name {
  display: flex;
  align-items: center;
  gap: var(--s-s);
}
.text {
  min-width: 0;
  overflow-wrap: anywhere;
}
:deep(.el-table__row) {
  cursor: pointer;
}
</style>
