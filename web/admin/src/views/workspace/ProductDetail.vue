<script setup lang="ts">
import { computed, ref } from 'vue'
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
import { act, confirmDanger } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { useCurrentLine, useLineWords } from '@/lib/lines'
import { linePath, productPath } from '@/lib/paths'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import { menuFor } from '@/workspaces/registry'
import DisplayEditor from './DisplayEditor.vue'
import ProductBasic from './ProductBasic.vue'
import ProtocolConfigView from './ProtocolConfigView.vue'
import RawProtocolConfig from './RawProtocolConfig.vue'
import type { AddedDefaults } from '@/api/services'
import '@/i18n/admin'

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
  const [products, catalog, agents] = await Promise.all([
    api.products.list(),
    api.catalog.get(),
    product.capabilities.includes('voice') && api.features.agents ? api.agents.list() : Promise.resolve([]),
  ])
  const adapter = catalog.protocols.find((x) => x.id === product.protocol)
  return { product, products, agents, adapter, hasDefaults: !!catalog.suggested?.[product.category] }
})

const tabs = computed(() => {
  const p = data.value?.product
  if (!p) return []
  return [
    'basic',
    'model',
    'display',
    ...(p.protocol_config && p.protocol ? ['protocol'] : []),
    ...(p.capabilities.includes('voice') && api.features.agents ? ['character'] : []),
  ]
})
const active = computed(() => {
  const wanted = String(route.query.tab ?? '')
  return tabs.value.includes(wanted) ? wanted : 'basic'
})
const characters = computed(() => !!line.value && menuFor(line.value).some((e) => e.id === 'characters'))

const added = ref<AddedDefaults>()
const addedKinds = ['capabilities', 'properties', 'reads', 'writes', 'services'] as const
const nothing = computed(() => !!added.value && addedKinds.every((k) => !added.value![k].length))
async function applyDefaults() {
  if (!(await confirmDanger(t('adm.defaults.confirm'), t('adm.defaults.button')))) return
  if (await act(async () => (added.value = await api.products.applyDefaults(id)))) await reload()
}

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
        <el-button v-if="data.hasDefaults && session.can('product.manage') && active !== 'display'" @click="applyDefaults">{{ t('adm.defaults.button') }}</el-button>
      </PageHeader>

      <el-tabs :model-value="active" @tab-change="(tab: string | number) => router.replace({ query: { tab: String(tab) } })">
        <el-tab-pane v-for="tab in tabs" :key="tab" :name="tab" :label="t(`product.tab.${tab}`)" />
      </el-tabs>

      <ProductBasic v-if="active === 'basic'" :product="data.product" :adapter="data.adapter" @update="save" />
      <div v-else-if="active === 'model'" class="live">
        <ThingModelEditor :model="data.product.thing_model" :presentation="data.product.presentation" :readonly="!session.can('product.manage')" @save="saveModel" @present="savePresentation" />
        <ConsolePreview class="preview" :line="line" :product="data.product" />
      </div>
      <DisplayEditor v-else-if="active === 'display'" :key="JSON.stringify(data.product.thing_model)" :product="data.product" :has-defaults="data.hasDefaults" @defaults="applyDefaults" />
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
    <el-dialog :model-value="!!added" :title="t('adm.defaults.title')" width="480" @close="added = undefined">
      <p v-if="nothing">{{ t('adm.defaults.nothing') }}</p>
      <dl v-else-if="added" class="facts">
        <template v-for="kind in addedKinds" :key="kind">
          <template v-if="added[kind].length">
            <dt>{{ t(`adm.defaults.${kind}`) }}</dt>
            <dd class="mono">{{ added[kind].join(', ') }}</dd>
          </template>
        </template>
      </dl>
    </el-dialog>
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
