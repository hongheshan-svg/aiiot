<script setup lang="ts">
// A form per writable property and per service of the thing model.
import { computed, reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import type { PropertyReport, ThingModel, ThingProperty, ThingService } from '@/api/types'
import { confirmDanger } from '@/lib/actions'
import { formatValue } from '@/lib/values'

const props = defineProps<{ model: ThingModel; reports: PropertyReport[]; device: string; disabled?: boolean; busy?: boolean }>()
const emit = defineEmits<{ write: [property: string, value: string]; invoke: [service: string, argument: string] }>()
const { t, locale } = useI18n()

const writable = computed(() => props.model.properties.filter((p) => p.access === 'rw'))
const services = computed(() => props.model.services)
const draft = reactive<Record<string, string | number | boolean | undefined>>({})
const problem = reactive<Record<string, string>>({})
const argument = reactive<Record<string, string>>({})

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
  // Switching a relay moves real electricity.
  if (p.type === 'bool' && !(await confirmDanger(t('control.confirmSwitch', { name: p.name, device: props.device, value: value ? t('common.on') : t('common.off') }), t('control.send')))) return
  emit('write', p.id, String(value))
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
  if (s.id === 'reboot' && !(await confirmDanger(t('control.confirmReboot', { device: props.device }), s.name))) return
  emit('invoke', s.id, text)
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
        </div>
        <div class="field">
          <el-select v-if="p.type === 'bool'" v-model="draft[p.id]" :placeholder="t('control.newValue')" :aria-label="p.name">
            <el-option :value="true" :label="t('common.on')" />
            <el-option :value="false" :label="t('common.off')" />
          </el-select>
          <el-select v-else-if="p.type === 'enum'" v-model="draft[p.id]" :placeholder="t('control.newValue')" :aria-label="p.name">
            <el-option v-for="o in p.options ?? []" :key="o" :value="o" :label="o" />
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
