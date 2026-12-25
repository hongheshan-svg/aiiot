<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import GenericNotice from '@/components/GenericNotice.vue'
import LineBadge from '@/components/LineBadge.vue'
import PageHeader from '@/components/PageHeader.vue'
import { lazy } from '@/lib/lazy'
import { useLineWords } from '@/lib/lines'
import { linePath } from '@/lib/paths'
import { useAsync } from '@/lib/useAsync'
import type { Line } from '@/workspaces/types'
import BasicDashboard from './BasicDashboard.vue'

const props = defineProps<{ line: Line }>()
const { t } = useI18n()
const words = useLineWords()

const { data, loading, error, reload } = useAsync(async () => {
  const [metrics, alarms, products] = await Promise.all([
    api.lines.metrics(props.line.categories),
    api.alarms.list(props.line.categories),
    api.products.list(),
  ])
  return { metrics, alarms, products: products.filter((p) => props.line.categories.includes(p.category)) }
})
const view = computed(() => lazy(props.line.module.dashboard))
</script>

<template>
  <PageHeader :title="words.name(line)" :subtitle="line.generic ? undefined : t(`ws.${line.module.id}.tagline`)">
    <template #lead><LineBadge :icon="line.icon" :tone="line.tone" :size="48" /></template>
  </PageHeader>
  <GenericNotice v-if="line.generic" />
  <AsyncState :loading="loading" :error="error" :rows="10" @retry="reload">
    <div v-if="data && !data.metrics.values.total" class="card">
      <AsyncState :loading="false" :error="null" empty :empty-text="t('line.noDevices', { devices: words.devices(line) })">
        <template #empty-action>
          <router-link :to="linePath(line.id, 'devices')"><el-button type="primary">{{ words.devices(line) }}</el-button></router-link>
        </template>
      </AsyncState>
    </div>
    <BasicDashboard v-else-if="data && !api.features.lineFigures" :line="line" :metrics="data.metrics" :alarms="data.alarms" />
    <component :is="view" v-else-if="data" :line="line" :metrics="data.metrics" :alarms="data.alarms" :products="data.products" />
  </AsyncState>
</template>
