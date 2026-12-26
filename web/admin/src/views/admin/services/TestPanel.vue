<script setup lang="ts">
// One small real call with the stored or the just typed values.
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { ServiceKind, ServiceTest, ServiceTestResult } from '@/api/admin'
import { errorDetails } from '@/lib/errors'
import { useFormat } from '@/lib/format'
import RecordButton from './RecordButton.vue'

const props = defineProps<{
  kind: ServiceKind
  platform: boolean
  /** What to test; null when the form is not fit to be sent. */
  input: () => ServiceTest | null
}>()
const emit = defineEmits<{ tested: [result: ServiceTestResult] }>()
const { t } = useI18n()
const fmt = useFormat()

const to = ref('')
const voice = ref('')
const audio = ref('')
const result = ref<ServiceTestResult | null>(null)
const problem = ref('')
const running = ref(false)

const addressed = computed(() => props.kind === 'email' || props.kind === 'sms' || props.kind === 'push')
const listens = computed(() => props.kind === 'asr' || props.kind === 'speaker')

async function run() {
  const base = props.input()
  if (!base) return
  result.value = null
  problem.value = ''
  running.value = true
  try {
    result.value = await api.admin.testService(
      { ...base, to: to.value.trim() || undefined, voice: voice.value.trim() || undefined, audio: audio.value || undefined },
      props.platform,
    )
    emit('tested', result.value)
  } catch (e) {
    problem.value = errorDetails(e)
  } finally {
    running.value = false
  }
}
</script>

<template>
  <div class="stack test">
    <p class="small muted">{{ t(`adm.svc.testWhat.${kind}`) }} {{ t('adm.svc.testCosts') }}</p>
    <el-input v-if="addressed" v-model="to" :aria-label="t(`adm.svc.to.${kind}`)" :placeholder="t(`adm.svc.to.${kind}`)" />
    <el-input v-if="kind === 'tts'" v-model="voice" :aria-label="t('adm.svc.voice')" :placeholder="t('adm.svc.voice')" />
    <RecordButton v-if="listens" v-model="audio" />
    <div><el-button :loading="running" @click="run">{{ t('adm.svc.test') }}</el-button></div>
    <p v-if="problem" class="danger-text multiline" role="alert">{{ problem }}</p>
    <div v-if="result" role="status" class="stack">
      <el-alert
        :type="result.ok ? 'success' : 'error'" :closable="false" show-icon
        :title="result.ok ? t('adm.svc.testOk', { ms: fmt.number(result.duration_ms) }) : t(`adm.svc.reasons.${result.reason ?? 'failed'}`)"
        :description="result.message || undefined"
      />
      <el-alert v-if="result.too_slow" type="warning" :closable="false" show-icon :title="t('adm.svc.tooSlow', { ms: fmt.number(result.first_ms ?? 0) })" />
      <p v-if="result.text" class="small">{{ t(kind === 'asr' ? 'adm.svc.heard' : 'adm.svc.answered') }}{{ result.text }}</p>
      <p v-else-if="result.ok && kind === 'asr'" class="small muted">{{ t('adm.svc.heardNothing') }}</p>
      <audio v-if="result.audio" controls :src="`data:audio/wav;base64,${result.audio}`" />
    </div>
  </div>
</template>

<style scoped>
.test p {
  margin: 0;
}
audio {
  max-width: 100%;
}
.danger-text {
  color: var(--tone-red);
  white-space: pre-line;
}
</style>
