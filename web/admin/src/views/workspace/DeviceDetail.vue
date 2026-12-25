<script setup lang="ts">
// The device page: the line module's header, then the tabs the product's
// capabilities bring.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import GenericNotice from '@/components/GenericNotice.vue'
import LineBadge from '@/components/LineBadge.vue'
import NotAvailable from '@/components/NotAvailable.vue'
import OnlineMark from '@/components/OnlineMark.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { lazy } from '@/lib/lazy'
import { useCurrentLine, useLineWords } from '@/lib/lines'
import { devicePath, linePath } from '@/lib/paths'
import { DEVICE_REFRESH_MS, useAutoRefresh } from '@/lib/refresh'
import { useAsync } from '@/lib/useAsync'
import { panelsFor, traitsOf } from '@/registry/panels'
import { useSession } from '@/stores/session'
import type { ListRow } from '@/workspaces/types'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()
const words = useLineWords()
const line = useCurrentLine()
const id = String(route.params.id)

const { data, loading, error, reload, refresh } = useAsync(async () => {
  const device = await api.devices.get(id)
  const [product, parent, catalog] = await Promise.all([
    api.products.get(device.product_id),
    device.parent_id ? api.devices.get(device.parent_id) : Promise.resolve(null),
    api.catalog.get(),
  ])
  // A link naming the wrong line still finds the device.
  const home = session.lines.find((l) => l.categories.includes(product.category))
  if (home && home.id !== line.value?.id) await router.replace({ path: devicePath(home.id, id), query: route.query })
  let below: ListRow[] = []
  if (traitsOf({ product, device }).has('gateway')) {
    const [page, products] = await Promise.all([api.devices.list({ parent_id: id, limit: 100 }), api.products.list()])
    below = page.items.map((d) => ({ id: d.id, device: d, product: products.find((p) => p.id === d.product_id) }))
  }
  const summaries = await api.devices.summaries([id, ...below.map((r) => r.id)])
  return {
    device,
    product,
    parent,
    onDemand: catalog.protocols.find((p) => p.id === product.protocol)?.details?.on_demand ?? product.capabilities.includes('voice'),
    summary: summaries[id],
    children: below.map((r) => ({ ...r, summary: summaries[r.id] })),
  }
})

// The page follows the device; what the operator is typing lives in the panels
// and is left alone.
useAutoRefresh(refresh, DEVICE_REFRESH_MS)

const header = computed(() => (data.value && line.value ? lazy(line.value.module.header(data.value.product.category)) : null))

/** Tabs the server has nothing for yet; the tab stays, and says so. */
const needs: Record<string, boolean> = {
  collection: api.features.collection,
  upgrade: api.features.firmware,
  debug: api.features.events,
}
// Which tabs there are is decided by the panel registry alone.
const panels = computed(() =>
  data.value ? panelsFor(data.value).map((p) => ({ id: p.id, component: needs[p.id] === false ? NotAvailable : lazy(p.component) })) : [],
)
const active = computed(() => {
  const wanted = String(route.query.tab ?? '')
  return panels.value.some((p) => p.id === wanted) ? wanted : 'overview'
})
const open = (tab: string | number) => router.replace({ query: { tab: String(tab) } })

function removed() {
  if (line.value) void router.push(linePath(line.value.id, 'devices'))
}
</script>

<template>
  <AsyncState :loading="loading && !data" :error="error" :rows="8" @retry="reload">
    <template v-if="data && line">
      <PageHeader :title="data.device.name">
        <template #lead><LineBadge :icon="line.icon" :tone="line.tone" :size="48" /></template>
        <template #crumbs>
          <el-breadcrumb separator="/">
            <el-breadcrumb-item :to="{ path: linePath(line.id, 'devices') }">{{ t(`ws.${line.module.id}.menu.devices`) }}</el-breadcrumb-item>
            <el-breadcrumb-item v-if="data.parent" :to="{ path: devicePath(line.id, data.parent.id) }">{{ data.parent.name }}</el-breadcrumb-item>
            <el-breadcrumb-item>{{ words.category(line, data.product.category) }} · {{ data.product.name }}</el-breadcrumb-item>
          </el-breadcrumb>
        </template>
        <OnlineMark :device="data.device" />
        <StatusTag :status="data.device.status" />
      </PageHeader>

      <GenericNotice v-if="line.generic" />
      <el-alert v-if="data.parent && !data.parent.online" class="notice" type="warning" show-icon :closable="false" :title="t('device.parentOffline')" />
      <el-alert v-else-if="data.device.answering === false" class="notice" type="warning" show-icon :closable="false" :title="t('device.silentNotice')" />
      <el-alert v-else-if="!data.device.online && data.device.status === 'active'" class="notice" type="info" show-icon :closable="false" :title="t(data.onDemand ? 'device.offlineTalks' : 'device.offlineNotice')" />

      <el-alert v-if="data.device.online && data.device.link_encrypted === false" class="notice" type="warning" show-icon :closable="false" :title="t('device.unencryptedNote')" />

      <component
        :is="header"
        v-if="header"
        class="header"
        :device="data.device"
        :product="data.product"
        :summary="data.summary"
        :parent="data.parent"
        :children="data.children"
        @changed="reload"
      />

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
.header {
  margin-bottom: var(--s-l);
}
</style>
