<script setup lang="ts">
// Wake words of one product of the line.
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
import RecordingsTab from './RecordingsTab.vue'
import SettingsTab from './SettingsTab.vue'
import StatisticsTab from './StatisticsTab.vue'
import WordsTab from './WordsTab.vue'
import '@/i18n/wake'

const props = defineProps<{ line: Line }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()

const { data, loading, error, reload } = useAsync(async () =>
  session.can('product.read')
    ? (await api.products.list()).filter((p) => props.line.categories.includes(p.category) && p.capabilities.includes('voice'))
    : [],
)

const TABS = { words: WordsTab, settings: SettingsTab, statistics: StatisticsTab, recordings: RecordingsTab }
const tab = computed(() => (String(route.query.tab) in TABS ? (String(route.query.tab) as keyof typeof TABS) : 'words'))
const product = computed(() => data.value?.find((p) => p.id === route.query.product) ?? data.value?.[0])
const open = (next: { tab?: string; product?: string }) => router.replace({ query: { ...route.query, ...next } })
</script>

<template>
  <PageHeader :title="t('wk.title')" :subtitle="t('wk.subtitle')" />
  <Denied v-if="!session.can('product.read')" />
  <AsyncState v-else :loading="loading && !data" :error="error" :empty="!data?.length" :empty-text="t('wk.none')" @retry="reload">
    <template v-if="product">
      <el-select :model-value="product.id" class="pick" :aria-label="t('wk.product')" @update:model-value="(id: string) => open({ product: id })">
        <el-option v-for="p in data" :key="p.id" :value="p.id" :label="p.name" />
      </el-select>
      <el-tabs :model-value="tab" @tab-change="(name: string | number) => open({ tab: String(name) })">
        <el-tab-pane v-for="(component, name) in TABS" :key="name" :name="name" :label="t(`wk.tabs.${name}`)">
          <component :is="component" v-if="tab === name" :key="product.id" :product="product" />
        </el-tab-pane>
      </el-tabs>
    </template>
  </AsyncState>
</template>

<style scoped>
.pick {
  width: min(360px, 100%);
  margin-bottom: var(--s-s);
}
</style>
