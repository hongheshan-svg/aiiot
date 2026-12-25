<script setup lang="ts">
import { computed, defineAsyncComponent, markRaw, type Component } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import CategoryIcon from '@/components/CategoryIcon.vue'
import OnlineMark from '@/components/OnlineMark.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useAsync } from '@/lib/useAsync'
import { panelsFor } from '@/registry/panels'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const id = String(route.params.id)

const { data, loading, error, reload } = useAsync(async () => {
  const device = await api.devices.get(id)
  const [product, parent] = await Promise.all([
    api.products.get(device.product_id),
    device.parent_id ? api.devices.get(device.parent_id) : Promise.resolve(null),
  ])
  return { device, product, parent }
})

// Which tabs there are is decided by the registry alone.
const loaded = new Map<string, Component>()
const panels = computed(() =>
  data.value
    ? panelsFor(data.value).map((p) => {
        if (!loaded.has(p.id)) loaded.set(p.id, markRaw(defineAsyncComponent(p.component)))
        return { id: p.id, component: loaded.get(p.id)! }
      })
    : [],
)
const active = computed(() => {
  const wanted = String(route.query.tab ?? '')
  return panels.value.some((p) => p.id === wanted) ? wanted : 'overview'
})
const open = (tab: string | number) => router.replace({ query: { tab: String(tab) } })

function removed() {
  void router.push('/devices')
}
</script>

<template>
  <AsyncState :loading="loading && !data" :error="error" :rows="8" @retry="reload">
    <template v-if="data">
      <PageHeader :title="data.device.name">
        <template #lead><CategoryIcon :category="data.product.category" :size="48" /></template>
        <template #crumbs>
          <el-breadcrumb separator="/">
            <el-breadcrumb-item :to="{ path: '/devices' }">{{ t('nav.devices') }}</el-breadcrumb-item>
            <el-breadcrumb-item v-if="data.parent" :to="{ path: `/devices/${data.parent.id}`, query: { tab: 'subdevices' } }">{{ data.parent.name }}</el-breadcrumb-item>
            <el-breadcrumb-item>{{ data.product.name }}</el-breadcrumb-item>
          </el-breadcrumb>
        </template>
        <OnlineMark :device="data.device" />
        <StatusTag :status="data.device.status" />
      </PageHeader>

      <el-alert v-if="data.parent && !data.parent.online" class="notice" type="warning" show-icon :closable="false" :title="t('device.parentOffline')" />
      <el-alert v-else-if="data.device.answering === false" class="notice" type="warning" show-icon :closable="false" :title="t('device.silentNotice')" />
      <el-alert v-else-if="!data.device.online && data.device.status === 'active'" class="notice" type="info" show-icon :closable="false" :title="t(data.product.protocol === 'xiaozhi' ? 'device.offlineTalks' : 'device.offlineNotice')" />

      <el-tabs :model-value="active" @tab-change="open">
        <el-tab-pane v-for="panel in panels" :key="panel.id" :name="panel.id" :label="t(`panels.${panel.id}`)" lazy>
          <component :is="panel.component" v-if="active === panel.id" :device="data.device" :product="data.product" :parent="data.parent" @changed="reload" @removed="removed" />
        </el-tab-pane>
      </el-tabs>
    </template>
  </AsyncState>
</template>

<style scoped>
.notice {
  margin-bottom: var(--s-m);
}
</style>
