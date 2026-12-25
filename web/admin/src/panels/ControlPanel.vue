<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { PendingCommand } from '@/api/types'
import ControlForms from '@/components/ControlForms.vue'
import AsyncState from '@/components/AsyncState.vue'
import { act, confirmDanger } from '@/lib/actions'
import { commandErrorText, outcomeTone, sendCommand } from '@/lib/commands'
import { errorText, fieldErrors } from '@/lib/errors'
import { useFormat } from '@/lib/format'
import { DEVICE_REFRESH_MS, useAutoRefresh } from '@/lib/refresh'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const { t, te } = useI18n()
const fmt = useFormat()
const session = useSession()

// Behind a gateway the link is the gateway's, and so is the product that decides.
const carrier = useAsync(async () => (props.parent ? await api.products.get(props.parent.product_id) : props.product))
const plainAllowed = computed(() => carrier.data.value?.allow_plaintext_control)

const writable = computed(() => props.product.thing_model.properties.filter((p) => p.access === 'rw'))
// What the device can be asked: its own list where there is one, else the product's.
const services = computed(() => props.device.services ?? props.product.thing_model.services)
const reports = useAsync(() => api.devices.data(props.device.id))
const commands = useAsync(() => api.devices.commands(props.device.id))

/** The first page and whatever "load more" added to it. */
const rows = shallowRef<PendingCommand[]>([])
const cursor = ref('')
watch(
  () => commands.data.value,
  (page) => {
    const first = page?.items ?? []
    // Older rows that "load more" added stay where they are.
    const seen = new Set(first.map((c) => c.id))
    const older = rows.value.slice(first.length).filter((c) => !seen.has(c.id))
    rows.value = [...first, ...older]
    if (!older.length) cursor.value = page?.next_cursor ?? ''
  },
  { immediate: true },
)
async function more() {
  await act(async () => {
    const page = await api.devices.commands(props.device.id, cursor.value)
    rows.value = [...rows.value, ...page.items]
    cursor.value = page.next_cursor
  })
}

useAutoRefresh(() => Promise.all([reports.refresh(), commands.refresh()]), DEVICE_REFRESH_MS)

const reachable = computed(() => (props.parent ? props.parent.online && props.device.answering !== false : props.device.online))
const allowed = computed(() => session.can('device.control'))
const disabled = computed(() => props.device.status === 'disabled')
const sending = ref(false)
const refused = ref<Record<string, string>>({})
const answers = ref<Record<string, unknown>>({})

const write = (property: string, value: number | string | boolean) =>
  send(property, () => api.devices.setProperty(props.device.id, property, value))
const invoke = (service: string, args: Record<string, unknown>) => send(service, () => api.devices.invoke(props.device.id, service, args))

async function send(target: string, run: () => Promise<PendingCommand>) {
  sending.value = true
  refused.value = {}
  const { command, error } = await sendCommand(run)
  sending.value = false
  if (command?.kind === 'invoke_service') answers.value = { ...answers.value, [target]: command.result }
  const fields = fieldErrors(error)
  // A refusal is put in words where it was asked for, not only in passing.
  const said = error && error.status > 0 && error.status < 500 ? errorText(error) : ''
  const own = fields[`values.${target}`] ?? fields[target] ?? (Object.entries(fields).map(([field, text]) => `${field}: ${text}`).join('; ') || said)
  if (own) refused.value = { [target]: own }
  // A command the platform took and refused says why there too.
  else if (command?.outcome === 'refused' && command.error_code) refused.value = { [target]: commandErrorText(command.error_code) }
  await Promise.all([commands.reload(), reports.reload()])
}

async function cancel(c: PendingCommand) {
  if (!(await confirmDanger(t('control.confirmCancel'), t('control.cancelCommand')))) return
  if (await act(() => api.devices.cancelCommand(props.device.id, c.id))) await commands.reload()
}

function nameOf(id: string): string {
  return writable.value.find((p) => p.id === id)?.name ?? (te(`control.builtin.${id}`) ? t(`control.builtin.${id}`) : id)
}
function targetName(c: PendingCommand): string {
  if (c.kind === 'set_property') return c.args.map((a) => nameOf(a.name)).join(t('common.listSeparator'))
  return services.value.find((s) => s.id === c.service)?.name ?? nameOf(c.service ?? '')
}
/** Values written; of a service call, only what was passed. */
function argumentText(c: PendingCommand): string {
  if (c.kind === 'set_property') return c.args.map((a) => a.value ?? '•••').join(', ')
  return c.args.map((a) => (a.value === null ? a.name : `${a.name}=${a.value}`)).join(', ')
}
</script>

<template>
  <div class="stack">
    <el-alert v-if="!allowed" type="info" show-icon :closable="false" :title="t('control.readOnlyRole')" />
    <el-alert v-if="disabled" type="error" show-icon :closable="false" :title="t('control.disabledDevice')" />
    <el-alert v-else-if="!reachable" type="warning" show-icon :closable="false" :title="t('control.offlineNote')" />
    <el-alert
      v-else-if="device.link_encrypted === false && plainAllowed !== undefined"
      :type="plainAllowed ? 'warning' : 'error'"
      show-icon
      :closable="false"
      :title="t(plainAllowed ? 'control.plainAllowed' : 'control.plainRefused')"
    />

    <ControlForms
      :model="product.thing_model"
      :reports="reports.data.value?.reports ?? []"
      :failed="reports.data.value?.failed"
      :services="device.services"
      :discovered-at="device.tools_discovered_at"
      :answers="answers"
      :device="device.name"
      :disabled="disabled || !allowed || sending"
      :busy="reports.loading.value"
      :refused="refused"
      @write="write"
      @invoke="invoke"
    />

    <section class="card">
      <div class="card-head">
        <h2>{{ t('control.queue') }}</h2>
        <el-button text round @click="commands.reload">{{ t('common.refresh') }}</el-button>
      </div>
      <AsyncState :loading="commands.loading.value" :error="commands.error.value" :empty="!rows.length" :empty-text="t('control.noCommands')" @retry="commands.reload">
        <el-table :data="rows">
          <el-table-column :label="t('control.command')" min-width="200">
            <template #default="{ row }">
              {{ targetName(row as PendingCommand) }}
              <span v-if="(row as PendingCommand).args.length" class="mono muted wrap-any"> ← {{ argumentText(row as PendingCommand) }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('control.state')" min-width="140">
            <template #default="{ row }">
              <el-tag :type="outcomeTone[(row as PendingCommand).outcome]" disable-transitions>{{ t(`control.outcome.${row.outcome}`) }}</el-tag>
              <div v-if="row.error_code && row.outcome !== 'applied'" class="tiny problem">{{ commandErrorText(row.error_code) }}</div>
              <div v-if="row.result !== undefined && row.result !== null" class="tiny mono muted answer" :title="JSON.stringify(row.result)">{{ typeof row.result === 'string' ? row.result : JSON.stringify(row.result) }}</div>
            </template>
          </el-table-column>
          <el-table-column :label="t('control.createdAt')" min-width="160"><template #default="{ row }">{{ fmt.dateTime(row.created_at) }}</template></el-table-column>
          <el-table-column :label="t('control.expiresAt')" min-width="160"><template #default="{ row }">{{ row.outcome === 'queued' || row.outcome === 'expired' ? fmt.dateTime(row.expires_at) : '—' }}</template></el-table-column>
          <el-table-column width="100" align="right">
            <template #default="{ row }">
              <el-button v-if="row.outcome === 'queued' && allowed" link type="danger" @click="cancel(row as PendingCommand)">{{ t('control.cancelCommand') }}</el-button>
            </template>
          </el-table-column>
        </el-table>
        <div v-if="cursor" class="more"><el-button text round @click="more">{{ t('common.loadMore') }}</el-button></div>
      </AsyncState>
    </section>
  </div>
</template>

<style scoped>
.answer {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow-wrap: anywhere;
}
.more {
  text-align: center;
}
.problem {
  margin: var(--s-xxs) 0 0;
  color: var(--c-danger);
}
</style>
