<script setup lang="ts">
import type { FormInstance, FormRules, UploadFile } from 'element-plus'
import { computed, reactive, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Device, DeviceGroup, ImportResult, Product } from '@/api/types'
import { act } from '@/lib/actions'
import { parseDeviceCsv } from '@/lib/csv'
import { fieldErrors } from '@/lib/errors'
import { toTree } from '@/lib/tree'
import type { Line } from '@/workspaces/types'

const props = defineProps<{ line: Line; products: Product[]; groups: DeviceGroup[] }>()
const emit = defineEmits<{ close: []; added: [] }>()
const { t } = useI18n()

const registrable = computed(() => props.products.filter((p) => p.provisioning === 'pre_registered'))
const mode = ref<'single' | 'file'>('single')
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
    // The demo's own rule; a server says itself what it refuses.
    ...(api.features.importDevices ? [{ pattern: /^[A-Za-z0-9_-]{4,32}$/, message: t('errors.device.serial_invalid'), trigger: 'blur' }] : []),
  ],
  address: [{ required: !!model.parent_id, message: t('add.addressRequired'), trigger: 'blur' }],
}))

const fileName = ref('')
const rows = ref<{ serial_number: string; name: string }[]>([])
const result = ref<ImportResult>()
const busy = ref(false)

async function pick(file: UploadFile) {
  if (!file.raw) return
  fileName.value = file.name
  rows.value = parseDeviceCsv(await file.raw.text())
  result.value = undefined
}

function sample() {
  fileName.value = 'sample.csv'
  // One good line of each kind of mistake, to show how they are reported.
  rows.value = parseDeviceCsv('serial_number,name\nSN-2027-0001,A\nSN-2027-0002,B\n,C\nab!,D\nSN-2027-0001,E')
  result.value = undefined
}

async function submit() {
  busy.value = true
  const group = model.group_id || null
  if (mode.value === 'single') {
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
  } else if (rows.value.length) {
    await act(async () => {
      result.value = await api.devices.import(model.product_id, group, rows.value)
      if (result.value.created) emit('added')
    })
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
      <el-radio-group v-if="api.features.importDevices" v-model="mode" class="mode">
        <el-radio-button value="single">{{ t('add.single') }}</el-radio-button>
        <el-radio-button value="file">{{ t('add.file') }}</el-radio-button>
      </el-radio-group>

      <template v-if="mode === 'single'">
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
      </template>

      <div v-else class="stack">
        <el-upload drag :auto-upload="false" :show-file-list="false" accept=".csv,text/csv" :on-change="pick">
          <p>{{ t('add.drop') }}</p>
          <p class="small muted mono">serial_number,name</p>
        </el-upload>
        <el-button link type="primary" class="sample" @click="sample">{{ t('add.useSample') }}</el-button>
        <p v-if="fileName" class="small">{{ t('add.parsed', { file: fileName, n: rows.length }, rows.length) }}</p>
        <template v-if="result">
          <el-alert :type="result.errors.length ? 'warning' : 'success'" :closable="false" show-icon :title="t('add.result', { ok: result.created, bad: result.errors.length })" />
          <el-table v-if="result.errors.length" :data="result.errors" max-height="200" size="small">
            <el-table-column :label="t('add.line')" prop="line" width="70" />
            <el-table-column :label="t('device.serial')" prop="serial" width="150" />
            <el-table-column :label="t('add.problem')"><template #default="{ row }">{{ t(`errors.${row.code}`) }}</template></el-table-column>
          </el-table>
        </template>
      </div>
    </el-form>
    <template #footer>
      <el-button @click="emit('close')">{{ t(result ? 'common.close' : 'common.cancel') }}</el-button>
      <el-button type="primary" :loading="busy" :disabled="mode === 'file' && (!rows.length || !!result)" @click="submit">
        {{ t(mode === 'single' ? 'add.submit' : 'add.import') }}
      </el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
p {
  margin: 0 0 var(--s-m);
}
.mode {
  margin-bottom: var(--s-l);
}
.sample {
  align-self: flex-start;
}
</style>
