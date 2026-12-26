<script setup lang="ts">
// Firmware of one product line: the library and the campaigns that send it out.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import Denied from '@/components/Denied.vue'
import PageHeader from '@/components/PageHeader.vue'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import type { Line } from '@/workspaces/types'
import CampaignsTab from './CampaignsTab.vue'
import LibraryTab from './LibraryTab.vue'
import '@/i18n/firmware'

const props = defineProps<{ line: Line }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()

const { data, loading, error, reload, refresh } = useAsync(async () => {
  if (!session.can('firmware.read')) return { products: [], library: [] }
  const [products, library] = await Promise.all([api.products.list(), api.firmware.list()])
  const own = products.filter((p) => props.line.categories.includes(p.category) && p.capabilities.includes('ota'))
  return { products: own, library: library.filter((f) => own.some((p) => p.id === f.product_id)) }
})

const tab = computed(() => (route.query.tab === 'campaigns' ? 'campaigns' : 'library'))
const open = (name: string | number) => router.replace({ query: { tab: String(name) } })
</script>

<template>
  <PageHeader :title="t('fw.title')" :subtitle="t('fw.subtitle')" />
  <Denied v-if="!session.can('firmware.read')" />
  <AsyncState v-else :loading="loading && !data" :error="error" :empty="!data?.products.length" :empty-text="t('fw.none')" @retry="reload">
    <template v-if="data">
      <el-alert class="trust" type="warning" show-icon :closable="false" :title="t('fw.trust')" />
      <el-tabs :model-value="tab" @tab-change="open">
        <el-tab-pane name="library" :label="t('fw.tabs.library')">
          <LibraryTab v-if="tab === 'library'" :products="data.products" :library="data.library" @changed="refresh" />
        </el-tab-pane>
        <el-tab-pane name="campaigns" :label="t('fw.tabs.campaigns')">
          <CampaignsTab v-if="tab === 'campaigns'" :line="line" :products="data.products" :library="data.library" />
        </el-tab-pane>
      </el-tabs>
    </template>
  </AsyncState>
</template>

<style scoped>
.trust {
  margin-bottom: var(--s-m);
}
</style>
