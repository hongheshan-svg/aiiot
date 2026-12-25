<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import type { Presentation, ThingModel } from '@/api/types'
import type { ProductPatch } from '@/api/services'
import AsyncState from '@/components/AsyncState.vue'
import ConsolePreview from '@/components/ConsolePreview.vue'
import LineBadge from '@/components/LineBadge.vue'
import PageHeader from '@/components/PageHeader.vue'
import ThingModelEditor from '@/components/ThingModelEditor.vue'
import { act } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { useCurrentLine, useLineWords } from '@/lib/lines'
import { linePath, productPath } from '@/lib/paths'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import { menuFor } from '@/workspaces/registry'
import ProductBasic from './ProductBasic.vue'
import ProtocolConfigView from './ProtocolConfigView.vue'
import RawProtocolConfig from './RawProtocolConfig.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const fmt = useFormat()
const words = useLineWords()
const session = useSession()
const line = useCurrentLine()
const id = String(route.params.id)

const { data, loading, error, reload } = useAsync(async () => {
  const product = await api.products.get(id)
  const home = session.lines.find((l) => l.categories.includes(product.category))
  if (home && home.id !== line.value?.id) await router.replace({ path: productPath(home.id, id), query: route.query })
  const [products, agents] = await Promise.all([
    api.products.list(),
    product.capabilities.includes('voice') && api.features.agents ? api.agents.list() : Promise.resolve([]),
  ])
  return { product, products, agents }
})

const tabs = computed(() => {
  const p = data.value?.product
  if (!p) return []
  return [
    'basic',
    'model',
    ...(p.protocol_config && p.protocol ? ['protocol'] : []),
    ...(p.capabilities.includes('voice') && api.features.agents ? ['character'] : []),
  ]
})
const active = computed(() => {
  const wanted = String(route.query.tab ?? '')
  return tabs.value.includes(wanted) ? wanted : 'basic'
})
const characters = computed(() => !!line.value && menuFor(line.value).some((e) => e.id === 'characters'))

async function saveModel(model: ThingModel, presentation?: Presentation) {
  if (await act(() => api.products.updateThingModel(id, model, presentation), t('common.saved'))) await reload()
}
async function savePresentation(presentation: Presentation) {
  if (await act(() => api.products.updatePresentation(id, presentation), t('common.saved'))) await reload()
}
async function save(patch: ProductPatch) {
  if (await act(() => api.products.update(id, patch), t('common.saved'))) await reload()
}
</script>

<template>
  <AsyncState :loading="loading && !data" :error="error" :rows="8" @retry="reload">
    <template v-if="data && line">
      <PageHeader :title="data.product.name" :subtitle="words.category(line, data.product.category)">
        <template #lead><LineBadge :icon="line.icon" :tone="line.tone" :size="48" /></template>
        <template #crumbs>
          <el-breadcrumb separator="/">
            <el-breadcrumb-item :to="{ path: linePath(line.id, 'products') }">{{ t(`ws.${line.module.id}.menu.products`) }}</el-breadcrumb-item>
          </el-breadcrumb>
        </template>
        <router-link :to="{ path: linePath(line.id, 'devices'), query: { product: data.product.id } }">
          <el-button>{{ t('product.seeDevices', { n: fmt.number(data.product.device_count) }, data.product.device_count) }}</el-button>
        </router-link>
      </PageHeader>

      <el-tabs :model-value="active" @tab-change="(tab: string | number) => router.replace({ query: { tab: String(tab) } })">
        <el-tab-pane v-for="tab in tabs" :key="tab" :name="tab" :label="t(`product.tab.${tab}`)" />
      </el-tabs>

      <ProductBasic v-if="active === 'basic'" :product="data.product" @update="save" />
      <div v-else-if="active === 'model'" class="live">
        <ThingModelEditor :model="data.product.thing_model" :presentation="data.product.presentation" :readonly="!session.can('product.manage')" @save="saveModel" @present="savePresentation" />
        <ConsolePreview class="preview" :line="line" :product="data.product" />
      </div>
      <RawProtocolConfig v-else-if="active === 'protocol' && data.product.protocol_config?.kind === 'raw'" :product="data.product" :value="data.product.protocol_config.value" @saved="reload" />
      <ProtocolConfigView v-else-if="active === 'protocol' && data.product.protocol_config && data.product.protocol_config.kind !== 'raw'" :product="data.product" :config="data.product.protocol_config" :products="data.products" />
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
        <router-link v-if="characters" :to="linePath(line.id, 'characters')" class="manage">{{ t('product.manageCharacters') }}</router-link>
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
.live {
  display: grid;
  grid-template-columns: minmax(0, 1.25fr) minmax(0, 1fr);
  gap: var(--s-l);
  align-items: start;
}
.preview {
  position: sticky;
  top: var(--s-m);
  max-height: calc(100vh - 24px);
  overflow-y: auto;
}
@media (max-width: 960px) {
  .live {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
