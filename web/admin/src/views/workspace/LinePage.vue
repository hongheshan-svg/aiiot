<script setup lang="ts">
// Every page of a product line: the three each line has, the module's own, and
// "not built yet" for the rest.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { lazy } from '@/lib/lazy'
import { useCurrentLine } from '@/lib/lines'
import NotFound from '@/views/NotFound.vue'
import Placeholder from '@/views/Placeholder.vue'
import { menuFor } from '@/workspaces/registry'
import DashboardPage from './DashboardPage.vue'
import DeviceList from './DeviceList.vue'
import ProductList from './ProductList.vue'

const { t } = useI18n()
const route = useRoute()
const line = useCurrentLine()
const page = computed(() => String(route.params.page))
const entry = computed(() => (line.value ? menuFor(line.value).find((e) => e.id === page.value) : undefined))
const shared: Record<string, typeof DashboardPage> = { dashboard: DashboardPage, devices: DeviceList, products: ProductList }
</script>

<template>
  <template v-if="line && entry">
    <component :is="shared[page]" v-if="shared[page]" :line="line" />
    <component :is="lazy(entry.page)" v-else-if="entry.page" :line="line" />
    <Placeholder v-else :title="t(`ws.${line.module.id}.menu.${page}`)" :text="t(`ws.${line.module.id}.placeholder.${page}`)" />
  </template>
  <NotFound v-else />
</template>
