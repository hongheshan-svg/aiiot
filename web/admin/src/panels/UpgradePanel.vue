<script setup lang="ts">
// The upgrade tab of a device: what it runs, what it could run, what is under
// way, and why nothing is sent to it.
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Firmware, Upgrade, UpgradeState } from '@/api/firmware'
import { idempotencyKey } from '@/api/http/client'
import AsyncState from '@/components/AsyncState.vue'
import Denied from '@/components/Denied.vue'
import { blockedBy, isRunning, newerReleases } from '@/derive/firmware'
import { act, confirmDanger } from '@/lib/actions'
import { upgradeError, upgradeTone } from '@/lib/firmware'
import { useFormat } from '@/lib/format'
import { pickText } from '@/lib/localized'
import { DEVICE_REFRESH_MS, useAutoRefresh } from '@/lib/refresh'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import type { PanelProps } from './props'
import '@/i18n/firmware'

const props = defineProps<PanelProps>()
const emit = defineEmits<{ changed: [] }>()
const { t, locale } = useI18n()
const fmt = useFormat()
const session = useSession()
const read = session.can('firmware.read')
const manage = computed(() => session.can('firmware.manage'))

const status = useAsync(async () => {
  if (!read) return null
  const [state, library] = await Promise.all([api.firmware.deviceState(props.device.id), api.firmware.list()])
  return { state, library }
})
useAutoRefresh(() => status.refresh(), DEVICE_REFRESH_MS)

const upgrades = computed(() => status.data.value?.state.upgrades ?? [])
const running = computed(() => upgrades.value.filter(isRunning))
const version = computed(() => status.data.value?.state.version || props.device.firmware_version)
const newer = computed(() => {
  const data = status.data.value
  if (!data) return []
  const of = (component: string, current: string) => newerReleases(data.library, props.product.id, component, data.state.board_type, current)
  const main = of('', version.value)[0]
  const parts = Object.entries(data.state.components).flatMap(([name, current]) => of(name, current)[0] ?? [])
  return main ? [main, ...parts] : parts
})
const blocked = computed(() => blockedBy({ ...props.device, firmware_version: version.value }, props.product, upgrades.value))
/** What the server would refuse whatever is asked. */
const refused = computed(() => blocked.value === 'disabled' || blocked.value === 'behind_gateway')
const libraryVersion = (u: Upgrade) => status.data.value?.library.find((f) => f.id === u.firmware_id)?.component

const busy = ref(false)
async function upgrade(image: Firmware) {
  const from = (image.component ? status.data.value!.state.components[image.component] : version.value) || '—'
  if (!(await confirmDanger(t('fw.device.confirm', { name: props.device.name, from, to: image.version }), t('fw.device.upgrade')))) return
  busy.value = true
  const attempt = idempotencyKey()
  if (await act(() => api.firmware.upgradeDevice(props.device.id, { firmware_id: image.id }, attempt), t('fw.device.requested'))) {
    await status.reload()
    emit('changed')
  }
  busy.value = false
}
async function cancel() {
  if (!(await confirmDanger(t('fw.device.confirmCancel', { name: props.device.name }), t('fw.device.cancel')))) return
  if (await act(() => api.firmware.cancelDevice(props.device.id), t('fw.device.cancelled'))) await status.reload()
}
</script>

<template>
  <Denied v-if="!read" />
  <AsyncState v-else :loading="status.loading.value && !status.data.value" :error="status.error.value" class="card" @retry="status.reload">
    <div v-if="status.data.value" class="stack">
      <el-alert v-if="blocked" type="warning" show-icon :closable="false" :title="t(`fw.device.blocked.${blocked}`)" />
      <section class="card">
        <dl class="facts">
          <dt>{{ t('fw.device.current') }}</dt>
          <dd class="num">{{ version || t('fw.device.unknown') }}</dd>
          <template v-if="Object.keys(status.data.value.state.components).length">
            <dt>{{ t('fw.device.components') }}</dt>
            <dd class="num">{{ Object.entries(status.data.value.state.components).map(([name, v]) => `${name} ${v}`).join(' · ') }}</dd>
          </template>
          <dt>{{ t('fw.device.available') }}</dt>
          <dd>
            <p v-if="!newer.length" class="muted line">{{ t('fw.device.upToDate') }}</p>
            <div v-for="image in newer" :key="image.id" class="offer">
              <span class="num"><strong>{{ image.version }}</strong> · {{ image.component || t('fw.mainComponent') }} · {{ fmt.bytes(image.size) }}</span>
              <span class="small">{{ pickText(image.release_notes, locale) }}</span>
              <el-button v-if="manage && !running.length" size="small" type="primary" :loading="busy" :disabled="refused" @click="upgrade(image)">
                {{ t('fw.device.upgrade') }}
              </el-button>
            </div>
          </dd>
        </dl>
      </section>

      <section v-if="running.length" class="card">
        <div class="card-head">
          <h2>{{ t('fw.device.running') }}</h2>
          <el-button v-if="manage" type="danger" plain @click="cancel">{{ t('fw.device.cancel') }}</el-button>
        </div>
        <p v-for="u in running" :key="u.id" class="line">
          <span class="num">{{ u.from_version || '—' }} → {{ u.to_version }}</span>
          <el-tag class="gap" :type="upgradeTone[u.status]" disable-transitions>{{ t(`fw.upgrade.state.${u.status}`) }}</el-tag>
          <span class="gap small muted">{{ t(`fw.upgrade.source.${u.source}`) }}</span>
          <span v-if="u.error" class="gap small">{{ upgradeError(u.error) }}</span>
        </p>
      </section>

      <section class="card">
        <div class="card-head"><h2>{{ t('fw.device.history') }}</h2></div>
        <p v-if="!upgrades.length" class="muted">{{ t('fw.device.noHistory') }}</p>
        <el-table v-else :data="upgrades" row-key="id">
          <el-table-column :label="t('fw.upgrade.from')" prop="from_version" min-width="90" />
          <el-table-column :label="t('fw.upgrade.to')" min-width="110">
            <template #default="{ row }">{{ row.to_version }} <span v-if="libraryVersion(row as Upgrade)" class="muted">{{ libraryVersion(row as Upgrade) }}</span></template>
          </el-table-column>
          <el-table-column :label="t('fw.upgrade.status')" min-width="150">
            <template #default="{ row }"><el-tag v-if="row.status" :type="upgradeTone[row.status as UpgradeState]" disable-transitions>{{ t(`fw.upgrade.state.${row.status}`) }}</el-tag></template>
          </el-table-column>
          <el-table-column :label="t('fw.upgrade.reason')" min-width="180">
            <template #default="{ row }">{{ row.error ? upgradeError(row.error) : '—' }}</template>
          </el-table-column>
          <el-table-column :label="t('fw.upgrade.sourceLabel')" min-width="110">
            <template #default="{ row }">{{ row.source ? t(`fw.upgrade.source.${row.source}`) : '' }}</template>
          </el-table-column>
          <el-table-column :label="t('fw.upgrade.time')" min-width="170">
            <template #default="{ row }">{{ fmt.dateTime(row.finished_at ?? row.requested_at) }}</template>
          </el-table-column>
        </el-table>
      </section>
    </div>
  </AsyncState>
</template>

<style scoped>
.line {
  margin: 0 0 var(--s-xs);
}
.gap {
  margin-left: var(--s-s);
}
.offer {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--s-s);
  margin-bottom: var(--s-xs);
}
</style>
