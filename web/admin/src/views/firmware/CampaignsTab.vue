<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import type { Campaign, Firmware } from '@/api/firmware'
import type { Product } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import { campaignName, campaignTone, takeChosen } from '@/lib/firmware'
import { useFormat } from '@/lib/format'
import { linePath } from '@/lib/paths'
import { DEVICE_REFRESH_MS, useAutoRefresh } from '@/lib/refresh'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import type { Line } from '@/workspaces/types'
import CampaignWizard from './CampaignWizard.vue'

const props = defineProps<{ line: Line; products: Product[]; library: Firmware[] }>()
const { t } = useI18n()
const fmt = useFormat()
const route = useRoute()
const router = useRouter()
const session = useSession()
const manage = computed(() => session.can('firmware.manage'))

const { data, loading, error, reload, refresh } = useAsync(async () =>
  (await api.firmware.campaigns())
    .filter((c) => props.products.some((p) => p.id === c.firmware.product_id))
    .sort((a, b) => b.created_at.localeCompare(a.created_at)),
)
useAutoRefresh(() => (data.value?.some((c) => c.status === 'running') ? refresh() : undefined), DEVICE_REFRESH_MS)

const chosen = takeChosen()
const creating = ref(route.query.new === '1' && manage.value)
const nameOf = (id: string) => props.products.find((p) => p.id === id)?.name ?? id
const pathOf = (id: string) => `${linePath(props.line.id, 'firmware')}/${encodeURIComponent(id)}`
const whom = (c: Campaign) =>
  c.target === 'percent' ? t('fw.campaign.share', { n: c.percent })
  : c.target === 'devices' ? t('fw.campaign.listed', { n: c.device_ids.length })
  : t('fw.campaign.target.all')

function created(campaign: Campaign) {
  creating.value = false
  void router.push(pathOf(campaign.id))
}
</script>

<template>
  <div class="stack">
    <div v-if="manage" class="row">
      <span class="spacer" />
      <el-button type="primary" @click="creating = true">{{ t('fw.campaign.new') }}</el-button>
    </div>
    <section class="card">
      <AsyncState :loading="loading && !data" :error="error" :empty="!data?.length" :empty-text="t('fw.campaign.empty')" @retry="reload">
        <el-table :data="data ?? []" row-key="id">
          <el-table-column :label="t('fw.campaign.name')" min-width="160">
            <template #default="{ row }">
              <router-link v-if="row.firmware" :to="pathOf(row.id)">{{ campaignName(row as Campaign) }}</router-link>
            </template>
          </el-table-column>
          <el-table-column :label="t('fw.campaign.firmware')" min-width="220">
            <template #default="{ row }">
              <template v-if="row.firmware">{{ nameOf(row.firmware.product_id) }} <strong class="num">{{ row.firmware.version }}</strong></template>
            </template>
          </el-table-column>
          <el-table-column :label="t('fw.campaign.whom')" min-width="160">
            <template #default="{ row }">{{ row.target ? whom(row as Campaign) : '' }}</template>
          </el-table-column>
          <el-table-column :label="t('fw.state')" min-width="110">
            <template #default="{ row }">
              <el-tag v-if="row.status" :type="campaignTone[row.status as Campaign['status']]" disable-transitions>{{ t(`fw.campaign.status.${row.status}`) }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('fw.campaign.created')" min-width="170">
            <template #default="{ row }">{{ fmt.dateTime(row.created_at) }}</template>
          </el-table-column>
        </el-table>
      </AsyncState>
    </section>
    <CampaignWizard v-if="creating" :products="products" :library="library" :chosen="chosen" @created="created" @close="creating = false" />
  </div>
</template>
