<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ThingProperty } from '@/api/types'
import { updateNode } from '../model/document'
import type { ReadBinding, ScadaProduct, ScreenDocument, ScreenNode, WriteBinding } from '../model/types'
import { symbolOf } from '../symbols/library'
import BindingPicker from './BindingPicker.vue'

const props = defineProps<{ document: ScreenDocument; node: ScreenNode; products: ScadaProduct[] }>()
const emit = defineEmits<{ change: [next: ScreenDocument] }>()
const { t } = useI18n()
const symbol = computed(() => symbolOf(props.node.symbol)!)

const numeric = (p: ThingProperty) => p.type === 'int' || p.type === 'float'
const readable = (type: 'bool' | 'number' | 'any') => (p: ThingProperty) =>
  type === 'bool' ? p.type === 'bool' : type === 'number' ? numeric(p) : true
const writable = (kind: 'switch' | 'setpoint') => (p: ThingProperty) => p.access === 'rw' && (kind === 'switch' ? p.type === 'bool' : numeric(p))

function setInput(input: string, binding: ReadBinding | null): void {
  const inputs = { ...props.node.inputs }
  if (binding) inputs[input] = binding
  else delete inputs[input]
  emit('change', updateNode(props.document, props.node.id, { inputs }))
}
function setAction(action: string, binding: ReadBinding | null, more: Partial<WriteBinding> = {}): void {
  const actions = { ...props.node.actions }
  if (binding) actions[action] = { offline: 'refuse', queueMinutes: 30, ...actions[action], ...more, role: binding.role, property: binding.property }
  else delete actions[action]
  emit('change', updateNode(props.document, props.node.id, { actions }))
}
</script>

<template>
  <div class="stack">
    <p v-if="!symbol.inputs.length && !symbol.actions.length" class="muted">{{ t('scada.data.noInputs') }}</p>
    <p v-else-if="!document.roles.length" class="muted">{{ t('scada.data.noRoles') }}</p>
    <template v-else>
      <template v-if="symbol.inputs.length">
        <h3>{{ t('scada.data.read') }}</h3>
        <BindingPicker
          v-for="input in symbol.inputs"
          :key="input.id"
          :label="t(`scada.input.${input.id}`)"
          :roles="document.roles"
          :products="products"
          :binding="node.inputs[input.id] ?? null"
          :accept="readable(input.type)"
          @change="(b) => setInput(input.id, b)"
        />
      </template>
      <template v-if="symbol.actions.length">
        <h3 class="write">{{ t('scada.data.write') }}</h3>
        <p class="muted tiny">{{ t('scada.data.writeNote') }}</p>
        <div v-for="action in symbol.actions" :key="action.id" class="stack tight">
          <BindingPicker
            :label="t(`scada.action.${action.id}`)"
            :roles="document.roles"
            :products="products"
            :binding="node.actions[action.id] ?? null"
            :accept="writable(action.kind)"
            @change="(b) => setAction(action.id, b)"
          />
          <template v-if="node.actions[action.id]">
            <label class="small">
              {{ t('scada.data.offline') }}
              <el-radio-group :model-value="node.actions[action.id]!.offline" size="small" @change="(v) => setAction(action.id, node.actions[action.id]!, { offline: v as 'queue' })">
                <el-radio-button value="refuse">{{ t('scada.data.refuse') }}</el-radio-button>
                <el-radio-button value="queue">{{ t('scada.data.queue') }}</el-radio-button>
              </el-radio-group>
            </label>
            <label v-if="node.actions[action.id]!.offline === 'queue'" class="small">
              {{ t('scada.data.minutes') }}
              <el-input-number :model-value="node.actions[action.id]!.queueMinutes" :min="1" :max="1440" size="small" controls-position="right" @change="(v) => v && setAction(action.id, node.actions[action.id]!, { queueMinutes: v })" />
            </label>
          </template>
        </div>
      </template>
    </template>
  </div>
</template>

<style scoped>
p,
h3 {
  margin: 0;
}
.write {
  padding-top: var(--s-s);
  border-top: 1px solid var(--c-hairline);
}
.tight {
  gap: var(--s-xs);
}
label {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--s-xxs);
}
</style>
