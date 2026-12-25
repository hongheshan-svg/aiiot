<script setup lang="ts">
// The secret lives only in this dialog's field until the request is over.
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { api } from '@/api'
import type { Credential, CredentialKind, CredentialUpdate } from '@/api/admin'
import { ApiError } from '@/api/services'
import { errorText, fieldErrors, fieldText } from '@/lib/errors'
import '@/i18n/admin'

const props = defineProps<{ credential: Credential | null }>()
const open = defineModel<boolean>({ required: true })
const emit = defineEmits<{ saved: [] }>()
const { t } = useI18n()

const blank = () => ({
  kind: 'llm' as CredentialKind, provider: '', name: '', enabled: true, is_default: false, languages: [] as string[],
  secret: '', removeSecret: false, changeSettings: false, baseUrl: '', endpoint: '', other: '',
})
const form = reactive(blank())
const errors = ref<Record<string, string>>({})
const problem = ref('')
const saving = ref(false)
const providers = computed(() => (form.kind === 'llm' ? ['anthropic', 'openai_compat'] : ['doubao']))

watch(open, (shown) => {
  errors.value = {}
  problem.value = ''
  // Emptied on the way out as well as on the way in.
  Object.assign(form, blank())
  const c = props.credential
  if (shown && c) Object.assign(form, { kind: c.kind, provider: c.provider, name: c.name, enabled: c.enabled, is_default: c.is_default, languages: [...c.languages] })
  else if (shown) form.changeSettings = true
})

function settings(): Record<string, unknown> | undefined {
  let config: Record<string, unknown> = {}
  if (form.other.trim()) {
    const parsed: unknown = JSON.parse(form.other)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new SyntaxError()
    config = parsed as Record<string, unknown>
  }
  if (form.baseUrl.trim()) config.base_url = form.baseUrl.trim()
  if (form.endpoint.trim()) config.endpoint = form.endpoint.trim()
  return config
}

async function save() {
  errors.value = {}
  problem.value = ''
  if (!form.name.trim()) errors.value.name = t('adm.cred.nameRequired')
  if (!form.provider) errors.value.provider = t('adm.cred.providerRequired')
  let config: Record<string, unknown> | undefined
  if (form.changeSettings) {
    try {
      config = settings()
    } catch {
      errors.value.other = t('adm.cred.badJson')
    }
  }
  if (Object.keys(errors.value).length) return
  const common = { name: form.name.trim(), enabled: form.enabled, is_default: form.is_default, languages: form.languages }
  saving.value = true
  try {
    if (props.credential) {
      const patch: CredentialUpdate = { ...common }
      if (config) patch.config = config
      if (form.removeSecret) patch.secret = ''
      else if (form.secret) patch.secret = form.secret
      await api.admin.updateCredential(props.credential.id, patch)
    } else {
      await api.admin.createCredential({ ...common, kind: form.kind, provider: form.provider, config, secret: form.secret || undefined })
    }
    ElMessage.success(t('common.saved'))
    open.value = false
    emit('saved')
  } catch (e) {
    // Codes and field names only: nothing of the request is repeated.
    errors.value = fieldErrors(e)
    if (e instanceof ApiError) {
      for (const f of e.fields) {
        if (f.field === 'config.base_url') errors.value.baseUrl = fieldText(f)
        else if (f.field === 'config.endpoint') errors.value.endpoint = fieldText(f)
        else if (f.field.startsWith('config')) errors.value.other = `${f.field}: ${fieldText(f)}`
      }
    }
    problem.value = errorText(e)
  } finally {
    form.secret = ''
    saving.value = false
  }
}
</script>

<template>
  <el-dialog v-model="open" :title="t(credential ? 'adm.cred.edit' : 'adm.cred.add')" width="560">
    <el-form label-position="top" autocomplete="off" @submit.prevent="save">
      <el-alert v-if="problem" type="error" :title="problem" :closable="false" show-icon />
      <el-form-item :label="t('adm.cred.kind')" :error="errors.kind">
        <el-radio-group v-model="form.kind" :disabled="!!credential" @change="form.provider = ''">
          <el-radio-button v-for="k in ['asr', 'llm', 'tts']" :key="k" :value="k">{{ t(`adm.cred.kinds.${k}`) }}</el-radio-button>
        </el-radio-group>
      </el-form-item>
      <el-form-item :label="t('adm.cred.provider')" :error="errors.provider">
        <el-select v-model="form.provider" :disabled="!!credential" filterable allow-create>
          <el-option v-for="p in providers" :key="p" :value="p" :label="p" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('adm.cred.name')" :error="errors.name">
        <el-input v-model="form.name" />
      </el-form-item>
      <el-form-item :label="t('adm.cred.languages')" :error="errors.languages">
        <el-select v-model="form.languages" multiple filterable allow-create :placeholder="t('adm.cred.anyLanguage')">
          <el-option v-for="l in ['zh-CN', 'en-US', 'ja-JP']" :key="l" :value="l" :label="l" />
        </el-select>
      </el-form-item>
      <el-form-item>
        <el-checkbox v-model="form.enabled">{{ t('adm.cred.enabled') }}</el-checkbox>
        <el-checkbox v-model="form.is_default">{{ t('adm.cred.defaultLong') }}</el-checkbox>
      </el-form-item>
      <el-form-item :label="t('adm.cred.secret')" :error="errors.secret">
        <el-input
          v-model="form.secret" type="password" autocomplete="new-password" :disabled="form.removeSecret"
          :placeholder="t(credential?.secret_set ? 'adm.cred.secretKeep' : 'adm.cred.secretNew')"
        />
        <el-checkbox v-if="credential?.secret_set" v-model="form.removeSecret" @change="form.secret = ''">{{ t('adm.cred.secretRemove') }}</el-checkbox>
      </el-form-item>
      <template v-if="credential">
        <p class="small muted">{{ t('adm.cred.changeNote', { fields: credential.config_fields.join(', ') || t('adm.none') }) }}</p>
        <el-form-item>
          <el-checkbox v-model="form.changeSettings">{{ t('adm.cred.change') }}</el-checkbox>
          <span v-if="form.changeSettings && credential.secret_set" class="small muted">{{ t('adm.cred.secretAgain') }}</span>
        </el-form-item>
      </template>
      <template v-if="form.changeSettings">
        <el-form-item :label="t('adm.cred.baseUrl')" :error="errors.baseUrl">
          <el-input v-model="form.baseUrl" />
          <span class="small muted">{{ t('adm.cred.addressHint') }}</span>
        </el-form-item>
        <el-form-item :label="t('adm.cred.endpoint')" :error="errors.endpoint">
          <el-input v-model="form.endpoint" />
        </el-form-item>
        <el-form-item :label="t('adm.cred.other')" :error="errors.other">
          <el-input v-model="form.other" type="textarea" :rows="3" class="mono" />
        </el-form-item>
      </template>
    </el-form>
    <template #footer>
      <el-button @click="open = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="saving" @click="save">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>
