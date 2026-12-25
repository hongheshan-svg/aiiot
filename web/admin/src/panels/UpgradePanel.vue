<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { UpgradeState } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import { act, confirmDanger } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const { t } = useI18n()
const fmt = useFormat()
const status = useAsync(() => api.devices.upgradeStatus(props.device.id))
const tone: Record<UpgradeState, 'success' | 'warning' | 'danger' | 'info' | 'primary'> = {
  none: 'info', pending: 'warning', downloading: 'primary', succeeded: 'success', failed: 'danger',
}

async function upgrade(version: string) {
  if (!(await confirmDanger(t('upgrade.confirm', { device: props.device.name, version }), t('upgrade.start')))) return
  if (await act(() => api.devices.upgrade([props.device.id]), t('upgrade.requested'))) await status.reload()
}
</script>

<template>
  <AsyncState :loading="status.loading.value" :error="status.error.value" class="card" @retry="status.reload">
    <div v-if="status.data.value" class="stack">
      <section class="card">
        <div class="card-head"><h2>{{ t('upgrade.title') }}</h2></div>
        <dl class="facts">
          <dt>{{ t('upgrade.current') }}</dt>
          <dd class="num">{{ status.data.value.current_version || '—' }}</dd>
          <dt>{{ t('upgrade.available') }}</dt>
          <dd v-if="status.data.value.available" class="num">
            {{ status.data.value.available.version }} · {{ fmt.bytes(status.data.value.available.size) }} ·
            {{ fmt.dateTime(status.data.value.available.released_at) }}
          </dd>
          <dd v-else>{{ t('upgrade.upToDate') }}</dd>
          <template v-if="status.data.value.available">
            <dt>{{ t('upgrade.notes') }}</dt>
            <dd>{{ status.data.value.available.release_notes }}</dd>
          </template>
        </dl>
        <el-alert v-if="status.data.value.state === 'pending'" class="note" type="warning" show-icon :closable="false" :title="t('upgrade.pending')" />
        <el-button
          v-else-if="status.data.value.available"
          class="note"
          type="primary"
          :disabled="device.status !== 'active'"
          @click="upgrade(status.data.value.available.version)"
        >
          {{ t('upgrade.start') }}
        </el-button>
      </section>
      <section class="card">
        <div class="card-head"><h2>{{ t('upgrade.history') }}</h2></div>
        <p v-if="!status.data.value.history.length" class="muted">{{ t('upgrade.noHistory') }}</p>
        <el-table v-else :data="status.data.value.history">
          <el-table-column :label="t('upgrade.from')" prop="from_version" />
          <el-table-column :label="t('upgrade.to')" prop="to_version" />
          <el-table-column :label="t('upgrade.result')">
            <template #default="{ row }"><el-tag :type="tone[row.state as UpgradeState]" disable-transitions>{{ t(`upgrade.state.${row.state}`) }}</el-tag></template>
          </el-table-column>
          <el-table-column :label="t('data.time')"><template #default="{ row }">{{ fmt.dateTime(row.time) }}</template></el-table-column>
        </el-table>
      </section>
    </div>
  </AsyncState>
</template>

<style scoped>
.note {
  margin-top: var(--s-l);
}
</style>
