<script setup lang="ts">
import { ElMessage } from 'element-plus'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { CommandState, PendingCommand } from '@/api/types'
import ControlForms from '@/components/ControlForms.vue'
import AsyncState from '@/components/AsyncState.vue'
import { act, confirmDanger } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const { t, te } = useI18n()
const fmt = useFormat()

const writable = props.product.thing_model.properties.filter((p) => p.access === 'rw')
const services = props.product.thing_model.services
const reports = useAsync(() => api.devices.properties(props.device.id))
const commands = useAsync(() => api.devices.commands(props.device.id))

const reachable = computed(() => (props.parent ? props.parent.online && props.device.answering !== false : props.device.online))
const disabled = computed(() => props.device.status !== 'active')

const write = (property: string, value: string) => report(() => api.devices.setProperty(props.device.id, property, value))
const invoke = (service: string, argument: string) => report(() => api.devices.invoke(props.device.id, service, argument))

async function report(run: () => Promise<PendingCommand>) {
  let queued = false
  const ok = await act(async () => {
    queued = (await run()).state === 'queued'
  })
  if (!ok) return
  ElMessage.success(t(queued ? 'control.queued' : 'control.done'))
  await Promise.all([commands.reload(), reports.reload()])
}

async function cancel(c: PendingCommand) {
  if (!(await confirmDanger(t('control.confirmCancel'), t('control.cancelCommand')))) return
  if (await act(() => api.devices.cancelCommand(c.id))) await commands.reload()
}

function targetName(c: PendingCommand): string {
  const found = c.kind === 'set_property' ? writable.find((p) => p.id === c.target) : services.find((s) => s.id === c.target)
  return found?.name ?? (te(`control.builtin.${c.target}`) ? t(`control.builtin.${c.target}`) : c.target)
}

const tone: Record<CommandState, 'success' | 'warning' | 'danger' | 'info' | 'primary'> = {
  queued: 'warning', sent: 'primary', succeeded: 'success', failed: 'danger', expired: 'info',
}
</script>

<template>
  <div class="stack">
    <el-alert v-if="disabled" type="error" show-icon :closable="false" :title="t('control.disabledDevice')" />
    <el-alert v-else-if="!reachable" type="warning" show-icon :closable="false" :title="t('control.offlineNote')" />

    <ControlForms
      :model="product.thing_model"
      :reports="reports.data.value ?? []"
      :device="device.name"
      :disabled="disabled"
      :busy="reports.loading.value"
      @write="write"
      @invoke="invoke"
    />

    <section class="card">
      <div class="card-head">
        <h2>{{ t('control.queue') }}</h2>
        <el-button text round @click="commands.reload">{{ t('common.refresh') }}</el-button>
      </div>
      <AsyncState :loading="commands.loading.value" :error="commands.error.value" :empty="!commands.data.value?.length" :empty-text="t('control.noCommands')" @retry="commands.reload">
        <el-table :data="commands.data.value">
          <el-table-column :label="t('control.command')" min-width="200">
            <template #default="{ row }">
              {{ targetName(row as PendingCommand) }}
              <span v-if="row.argument" class="mono muted wrap-any"> ← {{ row.argument }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('control.state')" min-width="140">
            <template #default="{ row }">
              <el-tag :type="tone[row.state as CommandState]" disable-transitions>{{ t(`control.commandState.${row.state}`) }}</el-tag>
              <div v-if="row.error" class="tiny problem">{{ t(`errors.${row.error}`) }}</div>
            </template>
          </el-table-column>
          <el-table-column :label="t('control.createdAt')" min-width="160"><template #default="{ row }">{{ fmt.dateTime(row.created_at) }}</template></el-table-column>
          <el-table-column :label="t('control.expiresAt')" min-width="160"><template #default="{ row }">{{ row.state === 'queued' || row.state === 'expired' ? fmt.dateTime(row.expires_at) : '—' }}</template></el-table-column>
          <el-table-column width="100" align="right">
            <template #default="{ row }">
              <el-button v-if="row.state === 'queued'" link type="danger" @click="cancel(row as PendingCommand)">{{ t('control.cancelCommand') }}</el-button>
            </template>
          </el-table-column>
        </el-table>
      </AsyncState>
    </section>
  </div>
</template>

<style scoped>
.problem {
  margin: var(--s-xxs) 0 0;
  color: var(--c-danger);
}
</style>
