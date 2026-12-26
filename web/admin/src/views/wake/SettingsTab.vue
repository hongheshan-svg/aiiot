<script setup lang="ts">
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { WakeSettings } from '@/api/wake'
import type { Product } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import { act } from '@/lib/actions'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'

const props = defineProps<{ product: Product }>()
const { t } = useI18n()
const session = useSession()
const manage = computed(() => session.can('product.manage'))

/** The select cannot hold null: '' stands for the built-in word. */
const form = reactive({ model_id: '', sensitivity: 'medium' as WakeSettings['sensitivity'], second_check: false })
const { data, loading, error, reload } = useAsync(async () => {
  const [words, settings, counts] = await Promise.all([
    api.wake.words(props.product.id), api.wake.settings(props.product.id), api.wake.recordingCounts(props.product.id),
  ])
  Object.assign(form, { ...settings, model_id: settings.model_id ?? '' })
  const released = words.flatMap((w) => w.models.filter((m) => m.state === 'released').map((m) => ({ id: m.id, label: `${w.text} · ${m.version} · ${m.engine} · ${m.chip}` })))
  return { released, agreed: counts.second_check_devices }
})

const busy = ref(false)
async function save() {
  busy.value = true
  await act(() => api.wake.setSettings(props.product.id, { ...form, model_id: form.model_id || null }), t('wk.settings.saved'))
  busy.value = false
}
</script>

<template>
  <AsyncState :loading="loading && !data" :error="error" :class="{ card: !data }" @retry="reload">
    <el-form v-if="data" class="card" label-position="top" :disabled="!manage" @submit.prevent="save">
      <el-form-item :label="t('wk.settings.model')">
        <el-select v-model="form.model_id" class="pick" :empty-values="[null, undefined]" :aria-label="t('wk.settings.model')">
          <el-option value="" :label="t('wk.settings.builtin')" />
          <el-option v-for="m in data.released" :key="m.id" :value="m.id" :label="m.label" />
        </el-select>
        <p class="hint">{{ t('wk.settings.modelHint') }}</p>
      </el-form-item>
      <el-form-item :label="t('wk.settings.sensitivity')">
        <el-radio-group v-model="form.sensitivity" :aria-label="t('wk.settings.sensitivity')">
          <el-radio v-for="level in ['low', 'medium', 'high']" :key="level" :value="level">{{ t(`wk.settings.levels.${level}`) }}</el-radio>
        </el-radio-group>
        <p class="hint">{{ t('wk.settings.sensitivityHint') }}</p>
      </el-form-item>
      <el-form-item :label="t('wk.settings.check')">
        <el-switch v-model="form.second_check" :active-text="t('wk.settings.checkOn')" :aria-label="t('wk.settings.checkOn')" />
        <p class="hint">{{ t('wk.settings.checkExplain') }}</p>
      </el-form-item>
      <el-alert class="gap" type="info" show-icon :closable="false" :title="data.agreed ? t('wk.settings.agreed', { n: data.agreed }) : t('wk.settings.agreedNone')" />
      <el-button v-if="manage" type="primary" :loading="busy" @click="save">{{ t('wk.settings.save') }}</el-button>
      <p v-else class="muted">{{ t('wk.settings.readOnly') }}</p>
    </el-form>
  </AsyncState>
</template>

<style scoped>
.pick {
  width: min(520px, 100%);
}
.hint {
  width: 100%;
  margin: 4px 0 0;
  font-size: 12px;
  line-height: 1.6;
  color: var(--c-secondary);
}
.gap {
  margin-bottom: var(--s-m);
}
</style>
