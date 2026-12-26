<script setup lang="ts">
import type { FormInstance, FormRules } from 'element-plus'
import { computed, reactive, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Device, DeviceGroup, Product } from '@/api/types'
import { act } from '@/lib/actions'
import { fieldErrors } from '@/lib/errors'
import { toTree } from '@/lib/tree'
import type { Line } from '@/workspaces/types'

const props = defineProps<{ line: Line; products: Product[]; groups: DeviceGroup[] }>()
const emit = defineEmits<{ close: []; added: [] }>()
const { t } = useI18n()

const registrable = computed(() => props.products.filter((p) => p.provisioning === 'pre_registered'))
const form = ref<FormInstance>()
const model = reactive({ product_id: registrable.value[0]?.id ?? '', group_id: '', serial_number: '', device_key: '', parent_id: '', address: '', name: '' })
const refused = ref<Record<string, string>>({})

/** Kinds of this line that carry other devices, and the devices of those kinds. */
const carriers = props.line.categories.filter((c) => props.line.module.traits?.(c).includes('gateway'))
const gateways = shallowRef<Device[]>([])
if (carriers.length) void act(async () => (gateways.value = (await api.devices.list({ categories: carriers, limit: 100 })).items))
const behind = computed(() => !carriers.includes(props.products.find((p) => p.id === model.product_id)?.category ?? ''))
const rules = computed<FormRules>(() => ({
  product_id: [{ required: true, message: t('add.productRequired'), trigger: 'change' }],
  serial_number: [
    {
      validator: (_rule, value: string, done) => done(value || model.device_key ? undefined : new Error(t('errors.device.serial_required'))),
      trigger: 'blur',
    },
  ],
  address: [{ required: !!model.parent_id, message: t('add.addressRequired'), trigger: 'blur' }],
}))

const busy = ref(false)

async function submit() {
  busy.value = true
  const group = model.group_id || null
  if (await form.value?.validate().catch(() => false)) {
    const parent = behind.value ? model.parent_id || null : null
    refused.value = {}
    const ok = await act(async () => {
      try {
        await api.devices.create({
          product_id: model.product_id, serial_number: model.serial_number.trim(), device_key: model.device_key.trim() || undefined,
          parent_id: parent, address: parent ? model.address.trim() : undefined, name: model.name, group_id: group,
        })
      } catch (e) {
        refused.value = fieldErrors(e)
        throw e
      }
    }, t('add.created'))
    if (ok) {
      emit('added')
      emit('close')
    }
  }
  busy.value = false
}
</script>

<template>
  <el-dialog :model-value="true" :title="t('devices.add')" width="560" @close="emit('close')">
    <p class="muted">{{ t('add.note') }}</p>
    <el-form ref="form" :model="model" :rules="rules" label-position="top">
      <el-form-item :label="t('device.product')" prop="product_id">
        <el-select v-model="model.product_id">
          <el-option v-for="p in registrable" :key="p.id" :value="p.id" :label="p.name" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('device.group')">
        <el-tree-select v-model="model.group_id" :data="toTree(groups)" node-key="id" :props="{ label: 'name' }" check-strictly default-expand-all clearable :placeholder="t('devices.noGroup')" style="width: 100%" />
      </el-form-item>
      <el-form-item :label="t('device.serial')" prop="serial_number" :error="refused.serial_number">
        <el-input v-model="model.serial_number" maxlength="64" />
      </el-form-item>
      <el-form-item :label="t('add.deviceKey')" :error="refused.device_key">
        <el-input v-model="model.device_key" maxlength="128" :placeholder="t('add.deviceKeyHint')" />
      </el-form-item>
      <template v-if="behind && gateways.length">
        <el-form-item :label="t('add.gateway')" :error="refused.parent_id">
          <el-select v-model="model.parent_id" :empty-values="[null, undefined]" :aria-label="t('add.gateway')">
            <el-option value="" :label="t('add.noGateway')" />
            <el-option v-for="g in gateways" :key="g.id" :value="g.id" :label="g.name" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="model.parent_id" :label="t('add.address')" prop="address" :error="refused.address">
          <el-input v-model="model.address" maxlength="64" />
        </el-form-item>
      </template>
      <el-form-item :label="t('add.nameOptional')">
        <el-input v-model="model.name" maxlength="64" />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="emit('close')">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="busy" @click="submit">{{ t('add.submit') }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
p {
  margin: 0 0 var(--s-m);
}
</style>
