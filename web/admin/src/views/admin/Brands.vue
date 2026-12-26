<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { api } from '@/api'
import type { BrandSettings, BrandText, BrandUpdate } from '@/api/admin'
import { ApiError } from '@/api/services'
import AsyncState from '@/components/AsyncState.vue'
import Denied from '@/components/Denied.vue'
import PageHeader from '@/components/PageHeader.vue'
import { errorDetails, errorText, fieldErrors } from '@/lib/errors'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import '@/i18n/admin'

const { t } = useI18n()
const fmt = useFormat()
const session = useSession()
const editable = computed(() => session.can('brand.manage'))

const { data: brands, loading, error, reload } = useAsync(() => api.admin.brands())
const chosen = ref('')
const brand = computed(() => brands.value?.find((b) => b.id === chosen.value) ?? brands.value?.[0])

const editableKeys = [
  'name', 'primary_color', 'secondary_color', 'dark_mode', 'activation_message', 'support_url', 'privacy_url', 'terms_url', 'terms_version',
  'features', 'login_methods', 'default_locale', 'supported_locales', 'localized', 'phone_calling_codes', 'regions',
  'voice_clone_limit',
] as const
type Draft = Pick<BrandSettings, (typeof editableKeys)[number]>
const copy = (b: BrandSettings): Draft => JSON.parse(JSON.stringify(Object.fromEntries(editableKeys.map((k) => [k, b[k]])))) as Draft
const form = ref<Draft>()
watch(brand, (b) => (form.value = b ? copy(b) : undefined), { immediate: true })

const errors = reactive<{ fields: Record<string, string> }>({ fields: {} })
const general = ref('')
const otherLocales = computed(() => (form.value?.supported_locales ?? []).filter((l) => l !== form.value?.default_locale))
const localized = (tag: string): BrandText => ((form.value!.localized[tag] ??= {}) as BrandText)

/** Only what differs is sent; lists and objects replace what is stored. */
function changes(): BrandUpdate {
  const before = copy(brand.value!)
  const now = JSON.parse(JSON.stringify(form.value)) as Draft
  for (const [tag, text] of Object.entries(now.localized)) {
    const kept = Object.fromEntries(Object.entries(text as BrandText).filter(([, v]) => v))
    if (Object.keys(kept).length) now.localized[tag] = kept
    else delete now.localized[tag]
  }
  return Object.fromEntries(editableKeys.filter((k) => JSON.stringify(before[k]) !== JSON.stringify(now[k])).map((k) => [k, now[k]])) as BrandUpdate
}

const saving = ref(false)
async function save() {
  const patch = changes()
  errors.fields = {}
  general.value = ''
  if (!Object.keys(patch).length) return void ElMessage.info(t('adm.brand.unchanged'))
  saving.value = true
  try {
    await api.admin.updateBrand(brand.value!.id, patch)
    ElMessage.success(t('common.saved'))
    await reload()
    await session.refresh()
  } catch (e) {
    errors.fields = fieldErrors(e)
    // Moderation names no field: the reason goes to the message that was changed.
    if (e instanceof ApiError && e.code === 'brand.content_rejected') {
      if (patch.activation_message !== undefined) errors.fields.activation_message = errorText(e)
      for (const [tag, text] of Object.entries(patch.localized ?? {})) {
        if (text.activation_message) errors.fields[`localized.${tag}.activation_message`] = errorText(e)
      }
    }
    general.value = errorDetails(e)
  } finally {
    saving.value = false
  }
}

const features = ['blufi', 'custom_agents', 'voice_clone', 'voiceprint'] as const
const logins = ['sms', 'email'] as const
const links = [['support', 'support_url'], ['privacy', 'privacy_url'], ['terms', 'terms_url']] as const
const locales = ['zh-CN', 'zh-TW', 'en-US', 'ja-JP']
</script>

<template>
  <PageHeader :title="t('nav.brand')" :subtitle="t('adm.brand.subtitle')">
    <el-select v-if="brands && brands.length > 1" :model-value="brand?.id" class="which" :aria-label="t('adm.brand.choose')" @update:model-value="(v: string) => (chosen = v)">
      <el-option v-for="b in brands" :key="b.id" :value="b.id" :label="b.name" />
    </el-select>
    <el-tag v-if="!editable" type="info">{{ t('adm.readOnly') }}</el-tag>
    <el-button v-if="editable && form" type="primary" :loading="saving" @click="save">{{ t('common.save') }}</el-button>
  </PageHeader>
  <Denied v-if="!session.can('brand.read')" />
  <AsyncState v-else :loading="loading && !brands" :error="error" :empty="!brand" :empty-text="t('adm.brand.none')" @retry="reload">
    <el-form v-if="form && brand" label-position="top" :disabled="!editable" class="stack" @submit.prevent="save">
      <el-alert v-if="general" type="error" :title="general" :closable="false" show-icon class="multiline" />
      <div class="grid grid-2">
        <section class="card">
          <div class="card-head"><h2>{{ t('adm.brand.basic') }}</h2></div>
          <el-form-item :label="t('adm.brand.name')" :error="errors.fields.name">
            <el-input v-model="form.name" maxlength="64" />
          </el-form-item>
          <el-form-item :label="t('adm.brand.primary')" :error="errors.fields.primary_color">
            <el-input v-model="form.primary_color" :placeholder="t('adm.brand.colorHint')" maxlength="7" />
          </el-form-item>
          <el-form-item :label="t('adm.brand.secondary')" :error="errors.fields.secondary_color">
            <el-input v-model="form.secondary_color" :placeholder="t('adm.brand.colorHint')" maxlength="7" />
          </el-form-item>
          <el-form-item :label="t('adm.brand.darkMode')" :error="errors.fields.dark_mode">
            <el-radio-group v-model="form.dark_mode">
              <el-radio-button v-for="m in ['system', 'light', 'dark']" :key="m" :value="m">{{ t(`adm.brand.darkModes.${m}`) }}</el-radio-button>
            </el-radio-group>
          </el-form-item>
        </section>
        <section class="card">
          <div class="card-head"><h2>{{ t('adm.brand.fixed') }}</h2></div>
          <dl class="facts">
            <dt>{{ t('adm.brand.appKey') }}</dt>
            <dd class="mono">{{ brand.app_key }}</dd>
            <dt>{{ t('adm.brand.logo') }}</dt>
            <dd>{{ brand.logo_url || '—' }}</dd>
            <dt>{{ t('adm.brand.domain') }}</dt>
            <dd>{{ brand.custom_domain ?? '—' }}</dd>
            <dt>{{ t('adm.brand.updated') }}</dt>
            <dd>{{ fmt.dateTime(brand.updated_at) }}</dd>
          </dl>
        </section>
        <section class="card">
          <div class="card-head"><h2>{{ t('adm.brand.texts') }}</h2></div>
          <el-form-item :label="t('adm.brand.activation')" :error="errors.fields.activation_message">
            <el-input v-model="form.activation_message" type="textarea" :rows="2" maxlength="200" show-word-limit />
            <span class="small muted">{{ t('adm.brand.activationHint') }}</span>
          </el-form-item>
          <el-form-item v-for="[key, field] in links" :key="field" :label="t(`adm.brand.${key}`)" :error="errors.fields[field]">
            <el-input v-model="form[field]" :placeholder="t('adm.brand.httpsOnly')" />
          </el-form-item>
          <el-form-item :label="t('adm.brand.termsVersion')" :error="errors.fields.terms_version">
            <el-input v-model="form.terms_version" />
          </el-form-item>
        </section>
        <section class="card">
          <div class="card-head"><h2>{{ t('adm.brand.languages') }}</h2></div>
          <el-form-item :label="t('adm.brand.defaultLocale')" :error="errors.fields.default_locale">
            <el-select v-model="form.default_locale" filterable allow-create>
              <el-option v-for="l in locales" :key="l" :value="l" :label="l" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('adm.brand.supported')" :error="errors.fields.supported_locales">
            <el-select v-model="form.supported_locales" multiple filterable allow-create>
              <el-option v-for="l in locales" :key="l" :value="l" :label="l" />
            </el-select>
          </el-form-item>
          <fieldset v-for="tag in otherLocales" :key="tag">
            <legend>{{ t('adm.brand.localized', { locale: tag }) }}</legend>
            <el-form-item :label="t('adm.brand.localizedName')" :error="errors.fields[`localized.${tag}.name`]">
              <el-input v-model="localized(tag).name" />
            </el-form-item>
            <el-form-item :label="t('adm.brand.activation')" :error="errors.fields[`localized.${tag}.activation_message`]">
              <el-input v-model="localized(tag).activation_message" maxlength="200" />
            </el-form-item>
            <el-form-item v-for="[key, field] in links" :key="field" :label="t(`adm.brand.${key}`)" :error="errors.fields[`localized.${tag}.${field}`]">
              <el-input v-model="localized(tag)[field]" />
            </el-form-item>
          </fieldset>
        </section>
        <section class="card">
          <div class="card-head"><h2>{{ t('adm.brand.features') }}</h2></div>
          <el-form-item :error="errors.fields.features">
            <el-checkbox-group v-model="form.features">
              <el-checkbox v-for="f in features" :key="f" :value="f">{{ t(`adm.brand.featureNames.${f}`) }}</el-checkbox>
            </el-checkbox-group>
          </el-form-item>
          <el-form-item v-if="form.features.includes('voice_clone')" :label="t('adm.brand.cloneLimit')" :error="errors.fields.voice_clone_limit">
            <el-input-number v-model="form.voice_clone_limit" :min="0" :max="100" :step="1" step-strictly />
            <span class="small muted">{{ t('adm.brand.cloneLimitHint') }}</span>
          </el-form-item>
          <el-form-item :label="t('adm.brand.logins')" :error="errors.fields.login_methods">
            <el-checkbox-group v-model="form.login_methods">
              <el-checkbox v-for="m in logins" :key="m" :value="m">{{ t(`adm.brand.loginNames.${m}`) }}</el-checkbox>
            </el-checkbox-group>
          </el-form-item>
          <el-form-item :label="t('adm.brand.calling')" :error="errors.fields.phone_calling_codes">
            <el-select v-model="form.phone_calling_codes" multiple filterable allow-create default-first-option>
              <el-option v-for="c in ['+86', '+852', '+1', '+81']" :key="c" :value="c" :label="c" />
            </el-select>
          </el-form-item>
        </section>
        <section class="card">
          <div class="card-head">
            <h2>{{ t('adm.brand.regions') }}</h2>
            <el-button v-if="editable" @click="form.regions.push({ code: '', name: '', api_base_url: '' })">{{ t('adm.brand.addRegion') }}</el-button>
          </div>
          <p v-if="errors.fields.regions" class="problem">{{ errors.fields.regions }}</p>
          <p v-if="!form.regions.length" class="muted">{{ t('adm.none') }}</p>
          <div v-for="(r, i) in form.regions" :key="i" class="region">
            <el-form-item :label="t('adm.brand.regionCode')" :error="errors.fields[`regions.${i}.code`]"><el-input v-model="r.code" /></el-form-item>
            <el-form-item :label="t('adm.brand.regionName')" :error="errors.fields[`regions.${i}.name`]"><el-input v-model="r.name" /></el-form-item>
            <el-form-item :label="t('adm.brand.regionUrl')" :error="errors.fields[`regions.${i}.api_base_url`]" class="wide">
              <el-input v-model="r.api_base_url" />
            </el-form-item>
            <el-button v-if="editable" @click="form.regions.splice(i, 1)">{{ t('adm.brand.remove') }}</el-button>
          </div>
        </section>
      </div>
    </el-form>
  </AsyncState>
</template>

<style scoped>
.which {
  width: 220px;
}
fieldset {
  border: 1px solid var(--c-hairline);
  border-radius: var(--r-banner);
}
.region {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: var(--s-s);
}
.region .wide {
  flex: 1;
  min-width: 220px;
}
.problem {
  color: var(--c-alert-text);
}
</style>
