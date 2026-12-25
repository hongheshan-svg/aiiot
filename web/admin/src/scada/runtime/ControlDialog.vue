<script setup lang="ts">
// Select, then confirm what is restated, then watch it go: nothing is sent by
// a single tap and nothing is sent twice.
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import { act } from '@/lib/actions'
import { useMediaQuery } from '@/lib/useMediaQuery'
import { read } from '../model/binding'
import { checkControl, type Command } from '../model/command'
import type { DemoConditions } from '../model/service'
import type { LiveFrame, ScadaProduct, ScreenNode, Site } from '../model/types'
import { symbolOf } from '../symbols/library'
import CommandProgress from './CommandProgress.vue'
import { useValueText } from './text'

const SELECT_SECONDS = 30

const props = defineProps<{
  node: ScreenNode
  site: Site
  devices: Record<string, string>
  products: ScadaProduct[]
  frame: LiveFrame
  conditions: DemoConditions
  commands: Command[]
}>()
const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()
const show = useValueText()
const narrow = useMediaQuery('(max-width: 640px)')

const names = Object.keys(props.node.actions)
const action = ref(names[0]!)
const kind = computed(() => symbolOf(props.node.symbol)!.actions.find((a) => a.id === action.value)!.kind)
const binding = computed(() => props.node.actions[action.value]!)
const device = computed(() => props.site.devices.find((d) => d.id === props.devices[binding.value.role]))
const property = computed(() =>
  props.products.find((p) => p.key === device.value?.product)?.properties.find((p) => p.id === binding.value.property),
)
const current = computed(() => read(binding.value, props.devices, props.frame))

const typed = ref('')
const value = computed<number | boolean>(() =>
  kind.value === 'switch' ? current.value.value !== true : typed.value.trim() ? Number(typed.value) : Number.NaN,
)
const verdict = computed(() =>
  checkControl({
    shared: false,
    permission: props.conditions.permission,
    property: property.value,
    value: value.value,
    online: current.value.device?.online ?? false,
    offlinePolicy: binding.value.offline,
    encrypted: props.conditions.encrypted,
    allowUnencrypted: props.conditions.optIn,
    currentQuality: current.value.quality,
  }),
)
// An empty box is not a mistake yet.
const refusal = computed(() => (verdict.value.ok || (verdict.value.reason === 'range' && !typed.value.trim() && kind.value === 'setpoint') ? null : verdict.value.reason))

const step = ref<'select' | 'confirm' | 'sent'>('select')
const left = ref(SELECT_SECONDS)
const expired = ref(false)
const sentId = ref('')
const sent = computed(() => props.commands.find((c) => c.id === sentId.value))
let timer: ReturnType<typeof setInterval> | undefined

function select(): void {
  step.value = 'confirm'
  expired.value = false
  left.value = SELECT_SECONDS
  timer = setInterval(() => {
    if (--left.value > 0) return
    clearInterval(timer)
    step.value = 'select'
    expired.value = true
  }, 1000)
}

const sending = ref(false)
async function send(): Promise<void> {
  if (sending.value || !device.value) return
  sending.value = true
  clearInterval(timer)
  const wanted = value.value
  await act(async () => {
    const command = await api.scada.control({
      siteId: props.site.id,
      deviceId: device.value!.id,
      property: binding.value.property,
      value: wanted,
      offline: binding.value.offline,
      queueMinutes: binding.value.queueMinutes,
    })
    sentId.value = command.id
    step.value = 'sent'
  })
  sending.value = false
}

watch(action, () => (typed.value = ''))
onBeforeUnmount(() => clearInterval(timer))

const measured = computed(() =>
  current.value.time ? new Intl.DateTimeFormat(locale.value, { timeStyle: 'medium' }).format(current.value.time) : '—',
)
const title = computed(() => String(props.node.props.label || t(`scada.symbol.${props.node.symbol}`)))
</script>

<template>
  <el-dialog :model-value="true" :title="t('scada.control.title', { name: title })" :width="narrow ? '94%' : '460px'" @close="emit('close')">
    <div v-if="step !== 'sent'" class="stack">
      <el-radio-group v-if="names.length > 1" v-model="action" :disabled="step === 'confirm'">
        <el-radio-button v-for="n in names" :key="n" :value="n">{{ t(`scada.action.${n}`) }}</el-radio-button>
      </el-radio-group>
      <dl class="facts">
        <dt>{{ t('scada.control.target') }}</dt>
        <dd>{{ site.name }} · {{ device?.name ?? t('scada.badge.unbound') }} · {{ property?.name ?? binding.property }}</dd>
        <dt>{{ t('scada.control.current') }}</dt>
        <dd>
          {{ show(current.value, property?.unit) }}
          <span class="muted small">{{ t('scada.control.measured', { time: measured }) }}</span>
          <el-tag v-if="current.quality !== 'good'" type="warning" size="small">{{ t(`scada.badge.${current.quality}`) }}</el-tag>
        </dd>
        <template v-if="kind === 'switch'">
          <dt>{{ t('scada.control.newValue') }}</dt>
          <dd><strong>{{ show(value) }}</strong></dd>
        </template>
      </dl>
      <label v-if="kind === 'setpoint'" class="stack field">
        <span>{{ t('scada.control.newValue') }}</span>
        <el-input v-model="typed" inputmode="decimal" :disabled="step === 'confirm'">
          <template v-if="property?.unit" #append>{{ property.unit }}</template>
        </el-input>
        <span v-if="property?.min !== undefined" class="muted small">{{ t('scada.control.range', { min: property.min, max: property.max, unit: property.unit ?? '' }) }}</span>
      </label>

      <el-alert v-if="expired" type="info" :closable="false" :title="t('scada.control.expired')" />
      <el-alert v-if="refusal" type="error" :closable="false" show-icon :title="t(`scada.refusal.${refusal}`)">
        <p v-if="refusal === 'unencrypted'">{{ t('scada.refusal.unencryptedHelp') }}</p>
      </el-alert>
      <el-alert v-else-if="verdict.ok && verdict.queue" type="warning" :closable="false" show-icon :title="t('scada.control.willQueue', { n: binding.queueMinutes })" />

      <div v-if="step === 'confirm'" class="restate">
        <p>{{ t('scada.control.restate', { site: site.name, device: device?.name, property: property?.name, from: show(current.value, property?.unit), to: show(value, property?.unit) }) }}</p>
        <p class="muted small">{{ t('scada.control.selected', { n: left }) }}</p>
      </div>
    </div>
    <div v-else-if="sent" class="stack">
      <p>
        <strong>{{ sent.deviceName }} · {{ sent.propertyName }} → {{ show(sent.value, sent.unit) }}</strong>
        <span class="muted small"> {{ t('scada.control.previous', { value: show(sent.previous, sent.unit) }) }}</span>
        <span v-if="sent.readback !== null" class="muted small"> · {{ t('scada.control.readback', { value: show(sent.readback, sent.unit) }) }}</span>
      </p>
      <CommandProgress :command="sent" />
    </div>
    <template #footer>
      <el-button @click="emit('close')">{{ step === 'sent' ? t('scada.control.close') : t('common.cancel') }}</el-button>
      <el-button v-if="step === 'select'" type="primary" :disabled="!verdict.ok" @click="select">{{ t('scada.control.next') }}</el-button>
      <el-button v-else-if="step === 'confirm'" type="danger" :disabled="!verdict.ok" :loading="sending" @click="send">{{ t('scada.control.confirm') }}</el-button>
      <el-button v-if="step === 'sent' && sent?.phase === 'queued'" @click="api.scada.cancel(sent.id)">{{ t('scada.run.cancelQueued') }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
p {
  margin: 0;
}
.field {
  gap: var(--s-xxs);
}
.restate {
  padding: var(--s-m) var(--s-l);
  border: 2px solid var(--c-danger);
  border-radius: var(--r-banner);
  color: var(--c-ink);
  font-weight: 600;
}
.restate .small {
  font-weight: 400;
}
</style>
