<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import type { ThingModel } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import CategoryIcon from '@/components/CategoryIcon.vue'
import PageHeader from '@/components/PageHeader.vue'
import { act } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { categoryKey } from '@/registry/categories'
import ProductBasic from './ProductBasic.vue'
import ProtocolConfigView from './ProtocolConfigView.vue'
import ThingModelEditor from './ThingModelEditor.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const fmt = useFormat()
const id = String(route.params.id)

const { data, loading, error, reload } = useAsync(async () => {
  const product = await api.products.get(id)
  const [products, agents] = await Promise.all([
    api.products.list(),
    product.capabilities.includes('voice') ? api.agents.list() : Promise.resolve([]),
  ])
  return { product, products, agents }
})

const tabs = computed(() => {
  const p = data.value?.product
  if (!p) return []
  return [
    'basic',
    'model',
    ...(p.protocol_config ? ['protocol'] : []),
    ...(p.capabilities.includes('voice') ? ['character'] : []),
  ]
})
const active = computed(() => {
  const wanted = String(route.query.tab ?? '')
  return tabs.value.includes(wanted) ? wanted : 'basic'
})

async function saveModel(model: ThingModel) {
  if (await act(() => api.products.updateThingModel(id, model), t('common.saved'))) await reload()
}
async function save(patch: { require_proof?: boolean; default_agent_id?: string | null }) {
  if (await act(() => api.products.update(id, patch), t('common.saved'))) await reload()
}
</script>

<template>
  <AsyncState :loading="loading && !data" :error="error" :rows="8" @retry="reload">
    <template v-if="data">
      <PageHeader :title="data.product.name" :subtitle="t(`category.${categoryKey(data.product.category)}`)">
        <template #lead><CategoryIcon :category="data.product.category" :size="48" /></template>
        <template #crumbs>
          <el-breadcrumb separator="/">
            <el-breadcrumb-item :to="{ path: '/products' }">{{ t('nav.products') }}</el-breadcrumb-item>
          </el-breadcrumb>
        </template>
        <router-link :to="{ path: '/devices', query: { product: data.product.id } }">
          <el-button>{{ t('product.seeDevices', { n: fmt.number(data.product.device_count) }, data.product.device_count) }}</el-button>
        </router-link>
      </PageHeader>

      <el-tabs :model-value="active" @tab-change="(tab: string | number) => router.replace({ query: { tab: String(tab) } })">
        <el-tab-pane v-for="tab in tabs" :key="tab" :name="tab" :label="t(`product.tab.${tab}`)" />
      </el-tabs>

      <ProductBasic v-if="active === 'basic'" :product="data.product" @require-proof="(v: boolean) => save({ require_proof: v })" />
      <ThingModelEditor v-else-if="active === 'model'" :model="data.product.thing_model" @save="saveModel" />
      <ProtocolConfigView v-else-if="active === 'protocol' && data.product.protocol_config" :product="data.product" :config="data.product.protocol_config" :products="data.products" />
      <section v-else-if="active === 'character'" class="card">
        <div class="card-head"><h2>{{ t('product.defaultCharacter') }}</h2></div>
        <p class="muted">{{ t('product.defaultCharacterNote') }}</p>
        <el-select
          class="agent"
          :empty-values="[null, undefined]"
          :model-value="data.product.default_agent_id ?? ''"
          :aria-label="t('product.defaultCharacter')"
          @change="(v: string) => save({ default_agent_id: v || null })"
        >
          <el-option value="" :label="t('product.noCharacter')" />
          <el-option v-for="a in data.agents" :key="a.id" :value="a.id" :label="a.name" />
        </el-select>
        <router-link to="/characters" class="manage">{{ t('product.manageCharacters') }}</router-link>
      </section>
    </template>
  </AsyncState>
</template>

<style scoped>
.agent {
  width: 320px;
}
.manage {
  margin-left: var(--s-l);
}
</style>
