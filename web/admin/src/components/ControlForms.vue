<script setup lang="ts">
// A form per writable property and per service of the thing model.
import { computed, reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import type { DeviceService, PropertyReport, ThingModel, ThingProperty, ThingService, ValueFailure } from '@/api/types'
import ServiceForm from '@/components/ServiceForm.vue'
import { confirmDanger } from '@/lib/actions'
import { commandErrorText } from '@/lib/commands'
import { useFormat } from '@/lib/format'
import { formatValue } from '@/lib/values'
import '@/i18n/admin'

const props = defineProps<{
  model: ThingModel
  reports: PropertyReport[]
  device: string
  disabled?: boolean
  busy?: boolean
  /** What the server refused, by property or service id. */
  refused?: Record<string, string>
  /** By property id, why its last change was not applied. */
  failed?: Record<string, ValueFailure>
  /** Of one device: its services, discovered ones included. */
  services?: DeviceService[]
  discoveredAt?: string | null
  /** By service id, what the device answered. */
  answers?: Record<string, unknown>
}>()
const emit = defineEmits<{ write: [property: string, value: number | string | boolean]; invoke: [service: string, args: Record<string, unknown>] }>()
const { t, locale } = useI18n()

const writable = computed(() => props.model.properties.filter((p) => p.access === 'rw'))
const services = computed<(ThingService & Partial<Pick<DeviceService, 'origin'>>)[]>(() => props.services ?? props.model.services)
const fmt = useFormat()
const draft = reactive<Record<string, string | number | boolean | undefined>>({})
const problem = reactive<Record<string, string>>({})

const bool = computed<[string, string]>(() => [t('common.on'), t('common.off')])
const current = (p: ThingProperty) => formatValue(props.reports.find((r) => r.property_id === p.id), p, locale.value, bool.value)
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
  const typedValue = p.type === 'bool' ? value === true : p.type === 'int' || p.type === 'float' ? Number(value) : String(value)
  const label =
    p.type === 'bool' ? t(value ? 'common.on' : 'common.off') : (p.options?.find((o) => o.value === value)?.name ?? `${value}${p.unit ? ` ${p.unit}` : ''}`)
  // Every write changes the real device; a relay moves real electricity.
  if (!(await confirmDanger(t('control.confirmSwitch', { name: p.name, device: props.device, value: label }), t('control.send')))) return
  emit('write', p.id, typedValue)
  draft[p.id] = undefined
}
</script>

<template>
  <div class="grid" :class="{ 'grid-2': writable.length && services.length }">
    <section v-if="writable.length" class="card">
      <div class="card-head"><h2>{{ t('control.properties') }}</h2></div>
      <div v-for="p in writable" :key="p.id" class="line">
        <div class="label">
          <strong>{{ p.name }}</strong>
          <span class="small muted">{{ t('control.current', { value: busy ? '…' : current(p) }) }}</span>
          <span v-if="failed?.[p.id]" class="tiny problem">{{ t('adm.tools.failed', { reason: commandErrorText(failed[p.id]!.code), time: fmt.relative(failed[p.id]!.at) }) }}</span>
        </div>
        <div class="field">
          <el-select v-if="p.type === 'bool'" v-model="draft[p.id]" :placeholder="t('control.newValue')" :aria-label="p.name">
            <el-option :value="true" :label="t('common.on')" />
            <el-option :value="false" :label="t('common.off')" />
          </el-select>
          <el-select v-else-if="p.type === 'enum'" v-model="draft[p.id]" :placeholder="t('control.newValue')" :aria-label="p.name">
            <el-option v-for="o in p.options ?? []" :key="o.value" :value="o.value" :label="o.name || o.value" />
          </el-select>
          <el-input v-else :model-value="typed(p)" @update:model-value="draft[p.id] = $event" :placeholder="range(p) || t('control.newValue')" :aria-label="p.name" @keyup.enter="send(p)">
            <template v-if="p.unit" #append>{{ p.unit }}</template>
          </el-input>
          <p v-if="problem[p.id] || refused?.[p.id]" class="problem small">{{ problem[p.id] || refused?.[p.id] }}</p>
        </div>
        <el-button :disabled="disabled" @click="send(p)">{{ t('control.send') }}</el-button>
      </div>
    </section>

    <section v-if="services.length" class="card">
      <div class="card-head"><h2>{{ t('control.services') }}</h2></div>
      <p v-if="discoveredAt !== undefined" class="small muted">
        {{ discoveredAt ? t('adm.tools.discovered', { time: fmt.dateTime(discoveredAt) }) : t('adm.tools.never') }}
      </p>
      <ServiceForm
        v-for="s in services" :key="s.id" class="line-service" :service="s" :device="device" :disabled="disabled" :refused="refused?.[s.id]"
        :answer="answers?.[s.id]" @invoke="(service, args) => emit('invoke', service, args)"
      />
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
.line-service + .line-service,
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
