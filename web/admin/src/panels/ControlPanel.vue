<script setup lang="ts">
import { ElMessage } from 'element-plus'
import { computed, reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { CommandState, PendingCommand, ThingProperty, ThingService } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import { act, confirmDanger } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { formatValue } from '@/lib/values'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const { t, te, locale } = useI18n()
const fmt = useFormat()

const writable = props.product.thing_model.properties.filter((p) => p.access === 'rw')
const services = props.product.thing_model.services
const reports = useAsync(() => api.devices.properties(props.device.id))
const commands = useAsync(() => api.devices.commands(props.device.id))

const draft = reactive<Record<string, string | number | boolean | undefined>>({})
const problem = reactive<Record<string, string>>({})
const argument = reactive<Record<string, string>>({})

const reachable = computed(() => (props.parent ? props.parent.online && props.device.answering !== false : props.device.online))
const disabled = computed(() => props.device.status !== 'active')
const bool = computed<[string, string]>(() => [t('common.on'), t('common.off')])
const current = (p: ThingProperty) => formatValue(reports.data.value?.find((r) => r.property_id === p.id), p, locale.value, bool.value)

const typed = (p: ThingProperty) => draft[p.id] as string | undefined
const range = (p: ThingProperty) => (p.min !== undefined && p.max !== undefined ? t('control.range', { min: p.min, max: p.max }) : '')

async function send(p: ThingProperty) {
  const value = draft[p.id]
  problem[p.id] = ''
  if (value === undefined || value === '') {
    problem[p.id] = t('control.valueRequired')
    return
  }
  if (p.type === 'int' || p.type === 'float') {
    const n = Number(value)
    if (Number.isNaN(n) || (p.type === 'int' && !Number.isInteger(n)) || (p.min !== undefined && n < p.min) || (p.max !== undefined && n > p.max)) {
      problem[p.id] = `${t('errors.device.value_out_of_range')} ${range(p)}`
      return
    }
  }
  // Switching a relay moves real electricity.
  if (p.type === 'bool' && !(await confirmDanger(t('control.confirmSwitch', { name: p.name, device: props.device.name, value: value ? t('common.on') : t('common.off') }), t('control.send')))) return
  await report(() => api.devices.setProperty(props.device.id, p.id, String(value)))
  draft[p.id] = undefined
}

async function invoke(s: ThingService) {
  problem[s.id] = ''
  const text = argument[s.id]?.trim() ?? ''
  if (text) {
    try {
      JSON.parse(text)
    } catch {
      problem[s.id] = t('control.badJson')
      return
    }
  }
  if (s.id === 'reboot' && !(await confirmDanger(t('control.confirmReboot', { device: props.device.name }), s.name))) return
  await report(() => api.devices.invoke(props.device.id, s.id, text))
}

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

    <div class="grid" :class="{ 'grid-2': writable.length && services.length }">
      <section v-if="writable.length" class="card">
        <div class="card-head"><h2>{{ t('control.properties') }}</h2></div>
        <div v-for="p in writable" :key="p.id" class="line">
          <div class="label">
            <strong>{{ p.name }}</strong>
            <span class="small muted">{{ t('control.current', { value: reports.loading.value ? '…' : current(p) }) }}</span>
          </div>
          <div class="field">
            <el-select v-if="p.type === 'bool'" v-model="draft[p.id]" :placeholder="t('control.newValue')" :aria-label="p.name">
              <el-option :value="true" :label="t('common.on')" />
              <el-option :value="false" :label="t('common.off')" />
            </el-select>
            <el-input v-else :model-value="typed(p)" @update:model-value="draft[p.id] = $event" :placeholder="range(p) || t('control.newValue')" :aria-label="p.name" @keyup.enter="send(p)">
              <template v-if="p.unit" #append>{{ p.unit }}</template>
            </el-input>
            <p v-if="problem[p.id]" class="problem small">{{ problem[p.id] }}</p>
          </div>
          <el-button :disabled="disabled" @click="send(p)">{{ t('control.send') }}</el-button>
        </div>
      </section>

      <section v-if="services.length" class="card">
        <div class="card-head"><h2>{{ t('control.services') }}</h2></div>
        <div v-for="s in services" :key="s.id" class="line">
          <div class="label">
            <strong>{{ s.name }}</strong>
            <span class="tiny muted mono wrap-any">{{ s.id }}</span>
          </div>
          <div class="field">
            <el-input v-if="s.input_schema" v-model="argument[s.id]" class="mono" :placeholder="t('control.arguments')" :aria-label="t('control.arguments')" />
            <p v-if="problem[s.id]" class="problem small">{{ problem[s.id] }}</p>
          </div>
          <el-button :disabled="disabled" @click="invoke(s)">{{ t('control.invoke') }}</el-button>
        </div>
      </section>
    </div>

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
.line {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr) auto;
  gap: var(--s-m);
  align-items: start;
  padding: var(--s-s) 0;
}
.line + .line {
  border-top: 1px solid var(--c-hairline);
}
.label {
  display: flex;
  flex-direction: column;
}
.label strong {
  color: var(--c-ink);
  font-weight: 500;
}
.field .el-select {
  width: 100%;
}
.problem {
  margin: var(--s-xxs) 0 0;
  color: var(--c-danger);
}
</style>
