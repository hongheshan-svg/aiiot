<script setup lang="ts">
// The form is drawn from the provider's description. The secret lives only in
// this dialog's field until the request is over.
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { api } from '@/api'
import type { Credential, CredentialUpdate, ServiceKind, ServiceProvider, ServiceTest } from '@/api/admin'
import { ApiError } from '@/api/services'
import { errorText, fieldErrors, fieldText } from '@/lib/errors'
import { blankValues, buildConfig, isAddress, localized, SECRET_FIELD, settingFields, type FormValues } from '@/lib/serviceForm'
import { useSession } from '@/stores/session'
import TestPanel from './TestPanel.vue'

const props = defineProps<{ kind: ServiceKind; providers: ServiceProvider[]; credential: Credential | null; platform: boolean }>()
const open = defineModel<boolean>({ required: true })
const emit = defineEmits<{ saved: []; tested: [] }>()
const { t, locale } = useI18n()
const session = useSession()
const text = (v: Record<string, string> | undefined) => localized(v, locale.value)

const blank = () => ({
  provider: '', name: '', enabled: true, is_default: false, languages: [] as string[], secret: '', removeSecret: false, changeSettings: false,
})
const form = reactive(blank())
const values = ref<FormValues>({})
const errors = ref<Record<string, string>>({})
const problem = ref('')
const saving = ref(false)

const provider = computed(() => props.providers.find((p) => p.name === form.provider))
const fields = computed(() => settingFields(provider.value))
const secretField = computed(() => provider.value?.fields.find((f) => f.id === SECRET_FIELD))
const mayAddress = computed(() => !!session.context?.may_set_vendor_address)

function choose(name: string) {
  form.provider = name
  values.value = blankValues(provider.value)
  form.secret = ''
  errors.value = {}
}

watch(open, (shown) => {
  errors.value = {}
  problem.value = ''
  // Emptied on the way out as well as on the way in.
  Object.assign(form, blank())
  values.value = {}
  const c = props.credential
  if (!shown) return
  if (c) {
    Object.assign(form, { name: c.name, enabled: c.enabled, is_default: c.is_default, languages: [...c.languages] })
    choose(c.provider)
  } else {
    form.changeSettings = true
    form.name = 'default'
    if (props.providers.length === 1) choose(props.providers[0]!.name)
  }
  // The page mounts the dialog already open the first time.
}, { immediate: true })

/** The settings typed, or undefined when the stored ones stay; null if wrong. */
function settings(): Record<string, unknown> | undefined | null {
  if (!form.changeSettings) return undefined
  const built = buildConfig(provider.value, values.value)
  // An address that this account may not set is kept by the server.
  if (!mayAddress.value) {
    for (const f of fields.value.filter(isAddress)) delete built.errors[f.id]
  }
  for (const [id, code] of Object.entries(built.errors)) errors.value[`config.${id}`] = fieldText({ field: id, code, detail: '' })
  return Object.keys(built.errors).length ? null : built.config
}

function refused(e: unknown) {
  // Codes and field names only: nothing of the request is repeated.
  errors.value = fieldErrors(e)
  const known = new Set(['name', 'provider', 'languages', SECRET_FIELD, ...fields.value.map((f) => `config.${f.id}`)])
  const rest = e instanceof ApiError ? e.fields.filter((f) => !known.has(f.field)).map((f) => `${f.field}: ${fieldText(f)}`) : []
  problem.value = [errorText(e), ...rest].join(' · ')
}

function testInput(): ServiceTest | null {
  errors.value = {}
  problem.value = ''
  if (!form.provider) {
    errors.value.provider = t('adm.svc.providerRequired')
    return null
  }
  const config = settings()
  if (config === null) return null
  const secret = form.secret || (form.removeSecret ? '' : undefined)
  return props.credential ? { credential_id: props.credential.id, config, secret } : { kind: props.kind, provider: form.provider, config, secret }
}

async function save() {
  errors.value = {}
  problem.value = ''
  if (!form.name.trim()) errors.value.name = t('adm.svc.nameRequired')
  if (!form.provider) errors.value.provider = t('adm.svc.providerRequired')
  const config = settings()
  if (config === null || Object.keys(errors.value).length) return
  const common = { name: form.name.trim(), enabled: form.enabled, is_default: form.is_default, languages: form.languages }
  saving.value = true
  try {
    if (props.credential) {
      const patch: CredentialUpdate = { ...common }
      if (config) patch.config = config
      if (form.removeSecret) patch.secret = ''
      else if (form.secret) patch.secret = form.secret
      await api.admin.updateCredential(props.credential.id, patch, props.platform)
    } else {
      await api.admin.createCredential(
        { ...common, kind: props.kind, provider: form.provider, config, secret: form.secret || undefined }, props.platform)
    }
    form.secret = ''
    ElMessage.success(t('common.saved'))
    open.value = false
    emit('saved')
  } catch (e) {
    refused(e)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <el-dialog v-model="open" :title="t(credential ? 'adm.svc.editTitle' : 'adm.svc.addTitle', { kind: t(`adm.svc.kinds.${kind}`) })" width="600">
    <el-form label-position="top" autocomplete="off" @submit.prevent="save">
      <el-alert v-if="problem" type="error" :title="problem" :closable="false" show-icon />
      <el-form-item :label="t('adm.svc.provider')" :error="errors.provider" required>
        <el-select :model-value="form.provider" :disabled="!!credential" :aria-label="t('adm.svc.provider')" @update:model-value="choose">
          <el-option v-for="p in providers" :key="p.name" :value="p.name" :label="text(p.title)" />
        </el-select>
        <span v-if="provider" class="small muted">{{ text(provider.purpose) }}</span>
      </el-form-item>
      <el-form-item :label="t('adm.svc.name')" :error="errors.name" required><el-input v-model="form.name" :aria-label="t('adm.svc.name')" /></el-form-item>

      <template v-if="provider">
        <el-form-item v-if="secretField" :label="text(secretField.name)" :error="errors.secret">
          <el-input
            v-model="form.secret" type="password" autocomplete="new-password" :disabled="form.removeSecret" :aria-label="text(secretField.name)"
            :placeholder="t(credential?.secret_set ? 'adm.svc.secretKeep' : 'adm.svc.secretNew')"
          />
          <span v-if="secretField.help" class="small muted">{{ text(secretField.help) }}</span>
          <el-checkbox v-if="credential?.secret_set" v-model="form.removeSecret" @change="form.secret = ''">{{ t('adm.svc.secretRemove') }}</el-checkbox>
        </el-form-item>

        <template v-if="credential && fields.length">
          <p class="small muted">{{ t('adm.svc.changeNote', { fields: credential.config_fields.join(', ') || t('adm.none') }) }}</p>
          <el-form-item>
            <el-checkbox v-model="form.changeSettings">{{ t('adm.svc.change') }}</el-checkbox>
            <span v-if="form.changeSettings && credential.secret_set" class="small muted">{{ t('adm.svc.secretAgain') }}</span>
          </el-form-item>
        </template>

        <template v-if="form.changeSettings">
          <el-form-item v-for="f in fields" :key="f.id" :label="text(f.name)" :error="errors[`config.${f.id}`]" :required="f.required">
            <el-switch v-if="f.type === 'boolean'" v-model="values[f.id] as boolean" :aria-label="text(f.name)" />
            <el-select v-else-if="f.type === 'choice'" v-model="values[f.id] as string" clearable :aria-label="text(f.name)" :placeholder="f.default === undefined ? '' : String(f.default)">
              <el-option v-for="c in f.choices ?? []" :key="c.value" :value="c.value" :label="text(c.name)" />
            </el-select>
            <el-input
              v-else v-model="values[f.id] as string" :type="f.type === 'object' ? 'textarea' : 'text'" :rows="3" :class="{ mono: f.type === 'object' }"
              :inputmode="f.type === 'integer' || f.type === 'number' ? 'decimal' : undefined" :disabled="isAddress(f) && !mayAddress"
              :aria-label="text(f.name)" :placeholder="f.default === undefined ? '' : t('adm.svc.defaultIs', { value: String(f.default) })"
            />
            <span v-if="isAddress(f) && !mayAddress" class="small muted">{{ t('adm.svc.addressPlatformOnly') }}</span>
            <span v-else-if="f.help" class="small muted">{{ text(f.help) }}</span>
          </el-form-item>
        </template>

        <el-form-item v-if="kind === 'asr' || kind === 'llm' || kind === 'tts'" :label="t('adm.svc.languages')" :error="errors.languages">
          <el-select v-model="form.languages" multiple filterable allow-create :aria-label="t('adm.svc.languages')" :placeholder="t('adm.svc.anyLanguage')">
            <el-option v-for="l in ['zh-CN', 'en-US', 'ja-JP']" :key="l" :value="l" :label="l" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-checkbox v-model="form.enabled">{{ t('adm.svc.enabled') }}</el-checkbox>
          <el-checkbox v-model="form.is_default">{{ t(platform ? 'adm.svc.defaultPlatform' : 'adm.svc.defaultTenant') }}</el-checkbox>
        </el-form-item>

        <template v-if="provider.testable && open">
          <el-divider content-position="left">{{ t('adm.svc.testFirst') }}</el-divider>
          <TestPanel :key="provider.name" :kind="kind" :platform="platform" :input="testInput" @tested="(r) => r.saved && emit('tested')" />
        </template>
      </template>
    </el-form>
    <template #footer>
      <el-button @click="open = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="saving" @click="save">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>
