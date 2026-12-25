<script setup lang="ts">
import type { FormInstance, FormRules } from 'element-plus'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import { act, confirmDanger } from '@/lib/actions'
import { toTree } from '@/lib/tree'
import { useAsync } from '@/lib/useAsync'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const emit = defineEmits<{ changed: []; removed: [] }>()
const { t } = useI18n()

const groups = useAsync(() => api.devices.groups())
const form = ref<FormInstance>()
const model = reactive({ name: props.device.name, group_id: props.device.group_id ?? '' })
const rules = computed<FormRules>(() => ({
  name: [
    { required: true, whitespace: true, message: t('config.nameRequired'), trigger: ['blur', 'change'] },
    { max: 64, message: t('config.nameTooLong'), trigger: ['blur', 'change'] },
  ],
}))

async function save() {
  if (!(await form.value?.validate().catch(() => false))) return
  const patch = { name: model.name.trim(), group_id: model.group_id || null }
  if (await act(() => api.devices.update(props.device.id, patch), t('common.saved'))) emit('changed')
}

async function toggle() {
  const disable = props.device.status !== 'disabled'
  if (disable && !(await confirmDanger(t('config.confirmDisable', { name: props.device.name }), t('config.disable')))) return
  if (await act(() => api.devices.setStatus([props.device.id], disable ? 'disabled' : 'active'), t('common.saved'))) emit('changed')
}

async function remove() {
  const key = props.device.child_count ? 'config.confirmDeleteGateway' : 'config.confirmDelete'
  if (!(await confirmDanger(t(key, { name: props.device.name, n: props.device.child_count }), t('common.delete')))) return
  if (await act(() => api.devices.remove([props.device.id]), t('config.deleted'))) emit('removed')
}
</script>

<template>
  <div class="grid grid-2">
    <section class="card">
      <div class="card-head"><h2>{{ t('config.basic') }}</h2></div>
      <AsyncState :loading="groups.loading.value" :error="groups.error.value" @retry="groups.reload">
        <el-form ref="form" :model="model" :rules="rules" label-position="top" @submit.prevent="save">
          <el-form-item :label="t('device.name')" prop="name">
            <el-input v-model="model.name" maxlength="200" />
          </el-form-item>
          <el-form-item v-if="!parent && groups.data.value?.length && product.provisioning === 'pre_registered'" :label="t('device.group')">
            <el-tree-select v-model="model.group_id" :data="toTree(groups.data.value)" node-key="id" :props="{ label: 'name' }" check-strictly default-expand-all clearable style="width: 100%" />
          </el-form-item>
          <el-form-item v-if="parent" :label="t('device.busAddress')">
            <el-input :model-value="device.address" disabled />
            <span class="small muted">{{ t('config.addressNote') }}</span>
          </el-form-item>
          <el-button type="primary" native-type="submit">{{ t('common.save') }}</el-button>
        </el-form>
      </AsyncState>
    </section>

    <section class="card">
      <div class="card-head"><h2>{{ t('config.danger') }}</h2></div>
      <div class="line">
        <p class="small muted">{{ t('config.disableNote') }}</p>
        <el-button @click="toggle">{{ t(device.status === 'disabled' ? 'config.enable' : 'config.disable') }}</el-button>
      </div>
      <div class="line">
        <p class="small muted">{{ t('config.deleteNote') }}</p>
        <el-button type="danger" plain @click="remove">{{ t('config.delete') }}</el-button>
      </div>
    </section>
  </div>
</template>

<style scoped>
.line {
  display: flex;
  align-items: center;
  gap: var(--s-l);
  padding: var(--s-s) 0;
}
.line + .line {
  border-top: 1px solid var(--c-hairline);
}
p {
  flex: 1;
  margin: 0;
}
</style>
