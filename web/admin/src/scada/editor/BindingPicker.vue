<script setup lang="ts">
// A role and one property of its product's thing model: never a device.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ThingProperty } from '@/api/types'
import type { ReadBinding, RoleDef, ScadaProduct } from '../model/types'

const props = defineProps<{
  roles: RoleDef[]
  products: ScadaProduct[]
  binding: ReadBinding | null
  accept: (p: ThingProperty) => boolean
  label: string
}>()
const emit = defineEmits<{ change: [binding: ReadBinding | null] }>()
const { t } = useI18n()

const propertiesOf = (role: string) => {
  const product = props.roles.find((r) => r.id === role)?.product
  return props.products.find((p) => p.key === product)?.properties.filter(props.accept) ?? []
}
const usable = computed(() => props.roles.filter((r) => propertiesOf(r.id).length))

function pickRole(role: string): void {
  if (!role) return emit('change', null)
  const list = propertiesOf(role)
  const keep = list.find((p) => p.id === props.binding?.property)
  emit('change', { role, property: (keep ?? list[0]!).id })
}
</script>

<template>
  <fieldset :data-binding="label">
    <legend class="small">{{ label }}</legend>
    <el-select :model-value="binding?.role ?? ''" size="small" :aria-label="`${label} ${t('scada.data.role')}`" @change="pickRole">
      <el-option value="" :label="t('scada.data.none')" />
      <el-option v-for="r in usable" :key="r.id" :value="r.id" :label="r.label" />
    </el-select>
    <el-select v-if="binding" :model-value="binding.property" size="small" :aria-label="`${label} ${t('scada.data.property')}`" @change="(v: string) => emit('change', { role: binding!.role, property: v })">
      <el-option v-for="p in propertiesOf(binding.role)" :key="p.id" :value="p.id" :label="p.unit ? `${p.name} (${p.unit})` : p.name" />
    </el-select>
  </fieldset>
</template>

<style scoped>
fieldset {
  display: flex;
  flex-direction: column;
  gap: var(--s-xxs);
  margin: 0;
  padding: 0;
  border: 0;
}
legend {
  padding: 0;
  color: var(--c-ink);
}
</style>
