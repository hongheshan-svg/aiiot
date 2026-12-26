<script setup lang="ts">
import type { FormInstance, FormRules } from 'element-plus'
import { computed, reactive, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import { ApiError } from '@/api/services'
import AsyncState from '@/components/AsyncState.vue'
import type { Device, DeviceRemoval } from '@/api/types'
import DangerDialog from '@/components/DangerDialog.vue'
import { ElMessage } from 'element-plus'
import { act, confirmDanger } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { useCurrentLine } from '@/lib/lines'
import { useSession } from '@/stores/session'
import { toTree } from '@/lib/tree'
import { useAsync } from '@/lib/useAsync'
import ClaimCodes from '@/views/workspace/ClaimCodes.vue'
import '@/i18n/admin'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const emit = defineEmits<{ changed: []; removed: [] }>()
const { t } = useI18n()

const groups = useAsync(() => api.devices.groups())
const session = useSession()
const manage = computed(() => session.can('device.manage'))
const line = useCurrentLine()
const fmt = useFormat()

/** Gateways this device could sit behind: none for a kind that is one itself. */
const carriers = (line.value?.categories ?? []).filter((c) => line.value?.module.traits?.(c).includes('gateway'))
const gateways = shallowRef<Device[]>([])
if (carriers.length && !carriers.includes(props.product.category) && !props.device.child_count) {
  void act(async () => (gateways.value = (await api.devices.list({ categories: carriers, limit: 100 })).items))
}
const attach = reactive({ parent_id: props.device.parent_id ?? '', address: props.device.address })
const move = (confirm?: string) => api.devices.moveToGateway(props.device.id, attach.parent_id || null, attach.address.trim(), confirm)
/** The server says somebody holds the device: the move asks for its key. */
const moveHeld = ref(false)
async function saveAttach() {
  const ok = await act(async () => {
    try {
      await move()
    } catch (e) {
      if (!(e instanceof ApiError) || e.code !== 'device.bound') throw e
      moveHeld.value = true
    }
  })
  if (ok && !moveHeld.value) moved()
}
function moved() {
  moveHeld.value = false
  ElMessage.success(t('config.moved'))
  emit('changed')
}
/** Through which gateway it is held; a device of its own is held directly. */
const through = computed(() => props.parent?.name)

const asking = ref<'reset' | 'delete'>()
const done = (what: 'reset' | 'delete', removed: DeviceRemoval) => {
  asking.value = undefined
  ElMessage.success(t(`adm.ops.${what}Done`, { conversations: removed.conversations, commands: removed.commands }))
  if (what === 'delete') emit('removed')
  else emit('changed')
}
const claiming = ref(false)
async function revoke() {
  if (!(await confirmDanger(t('adm.claim.confirmRevoke', { name: props.device.name }), t('adm.claim.revoke')))) return
  if (await act(() => api.devices.revokeClaimCode(props.device.id), t('adm.claim.revoked'))) emit('changed')
}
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
</script>

<template>
  <div class="grid grid-2">
    <section class="card">
      <div class="card-head"><h2>{{ t('config.basic') }}</h2></div>
      <AsyncState :loading="groups.loading.value" :error="groups.error.value" @retry="groups.reload">
        <el-form ref="form" :disabled="!manage" :model="model" :rules="rules" label-position="top" @submit.prevent="save">
          <el-form-item :label="t('device.name')" prop="name">
            <el-input v-model="model.name" maxlength="200" />
          </el-form-item>
          <el-form-item v-if="!parent && groups.data.value?.length && (product.provisioning === 'pre_registered' || !api.features.ownership)" :label="t('device.group')">
            <el-tree-select v-model="model.group_id" :data="toTree(groups.data.value)" node-key="id" :props="{ label: 'name' }" check-strictly default-expand-all clearable style="width: 100%" />
          </el-form-item>
          <el-form-item v-if="parent && !gateways.length" :label="t('device.busAddress')">
            <el-input :model-value="device.address" disabled />
            <span class="small muted">{{ t('config.addressNote') }}</span>
          </el-form-item>
          <el-button v-if="manage" type="primary" native-type="submit">{{ t('common.save') }}</el-button>
        </el-form>
      </AsyncState>
    </section>

    <section v-if="gateways.length && manage" class="card">
      <div class="card-head"><h2>{{ t('config.attach') }}</h2></div>
      <el-form label-position="top" @submit.prevent="saveAttach">
        <el-form-item :label="t('add.gateway')">
          <el-select v-model="attach.parent_id" :empty-values="[null, undefined]" :aria-label="t('add.gateway')">
            <el-option value="" :label="t('add.noGateway')" />
            <el-option v-for="g in gateways" :key="g.id" :value="g.id" :label="g.name" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="attach.parent_id" :label="t('add.address')">
          <el-input v-model="attach.address" maxlength="64" />
        </el-form-item>
        <el-button type="primary" native-type="submit" :disabled="(attach.parent_id === (device.parent_id ?? '') && attach.address === device.address) || (!!attach.parent_id && !attach.address.trim())">{{ t('config.saveAttach') }}</el-button>
      </el-form>
    </section>

    <section v-if="manage && product.provisioning === 'pre_registered' && !device.parent_id" class="card">
      <div class="card-head"><h2>{{ t('adm.claim.section') }}</h2></div>
      <p class="small muted">{{ t(device.bound ? 'adm.claim.boundNote' : 'adm.claim.sectionNote') }}</p>
      <p class="small">
        {{ t(`adm.claim.state.${device.claim_code?.state ?? 'none'}`) }}
        <template v-if="device.claim_code?.state === 'active' || device.claim_code?.state === 'expired'">
          {{ t('adm.claim.expiry', { expires: device.claim_code.expires_at ? fmt.dateTime(device.claim_code.expires_at) : t('adm.claim.never') }) }}
        </template>
      </p>
      <div class="row">
        <el-button v-if="!device.bound" type="primary" @click="claiming = true">{{ t('adm.claim.make') }}</el-button>
        <el-button :disabled="device.claim_code?.state !== 'active'" @click="revoke">{{ t('adm.claim.revoke') }}</el-button>
      </div>
    </section>

    <section v-if="manage || session.can('device.reset') || session.can('device.delete')" class="card">
      <div class="card-head"><h2>{{ t('config.danger') }}</h2></div>
      <div v-if="manage" class="line">
        <p class="small muted">{{ t('config.disableNote') }}</p>
        <el-button @click="toggle">{{ t(device.status === 'disabled' ? 'config.enable' : 'config.disable') }}</el-button>
      </div>
      <div v-if="session.can('device.reset')" class="line">
        <p class="small muted">{{ t('adm.ops.resetNote') }}</p>
        <el-button type="danger" plain @click="asking = 'reset'">{{ t('adm.ops.reset') }}</el-button>
      </div>
      <div v-if="session.can('device.delete')" class="line">
        <p class="small muted">{{ device.child_count ? t('adm.ops.deleteBehind', { n: device.child_count }, device.child_count) : t('config.deleteNote') }}</p>
        <el-button type="danger" plain :disabled="!!device.child_count" @click="asking = 'delete'">{{ t('config.delete') }}</el-button>
      </div>
    </section>

    <DangerDialog
      v-if="asking === 'reset'"
      :title="t('adm.ops.resetTitle', { name: device.name })"
      :confirm="t('adm.ops.reset')"
      :intro="t('adm.ops.resetIntro')"
      :device-key="device.device_key"
      :held="!!device.bound"
      :gateway="through"
      may-take
      :run="(confirm, attempt) => api.devices.reset(device.id, confirm, attempt)"
      @done="(r) => done('reset', r)"
      @close="asking = undefined"
    />
    <DangerDialog
      v-if="asking === 'delete'"
      :title="t('adm.ops.deleteTitle', { name: device.name })"
      :confirm="t('config.delete')"
      :intro="t('adm.ops.deleteIntro')"
      :device-key="device.device_key"
      :held="!!device.bound"
      :gateway="through"
      may-take
      :run="(confirm, attempt) => api.devices.remove(device.id, confirm, attempt)"
      @done="(r) => done('delete', r)"
      @close="asking = undefined"
    />
    <DangerDialog
      v-if="moveHeld"
      :title="t('adm.ops.moveTitle', { name: device.name })"
      :confirm="t('adm.ops.move')"
      :intro="t('adm.ops.moveIntro')"
      :device-key="device.device_key"
      held
      :gateway="through"
      :may-take="session.can('device.reset')"
      :run="(confirm) => move(confirm)"
      @done="moved"
      @close="moveHeld = false"
    />
    <ClaimCodes v-if="claiming" :devices="[device]" @made="emit('changed')" @close="claiming = false" />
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
.line p {
  flex: 1;
  margin: 0;
}
</style>
