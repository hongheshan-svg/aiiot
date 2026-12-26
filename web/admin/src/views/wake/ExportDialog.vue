<script setup lang="ts">
// Takes recordings out, one request each, into archives of a bounded size. What
// is asked for is written to the audit log, so nothing is fetched before the
// warning is accepted.
import { onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { WakeSample } from '@/api/wake'
import type { Product } from '@/api/types'
import { errorDetails } from '@/lib/errors'
import { PART, collect } from './export'

const props = defineProps<{ product: Product; total: number }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()

const agreed = ref(false)
const busy = ref(false)
const done = ref(0)
const message = ref('')
const problem = ref('')
let stopped = false

function save(name: string, parts: Uint8Array<ArrayBuffer>[]) {
  const url = URL.createObjectURL(new Blob(parts, { type: 'application/zip' }))
  const link = document.createElement('a')
  link.href = url
  link.download = name
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

async function start() {
  if (busy.value || !agreed.value) return
  busy.value = true
  stopped = false
  done.value = 0
  message.value = ''
  problem.value = ''
  try {
    const samples: WakeSample[] = []
    let cursor: string | undefined
    do {
      const page = await api.wake.samples(props.product.id, cursor)
      samples.push(...page.items)
      cursor = page.next_cursor || undefined
    } while (cursor && !stopped)
    const stamp = new Date().toISOString().slice(0, 10)
    const made = await collect(samples, (id) => api.wake.sample(id), {
      stopped: () => stopped,
      progress: (n) => (done.value = n),
      archive: (parts, index, count) => save(`wake-recordings-${stamp}${count > 1 ? `-${index + 1}` : ''}.zip`, parts),
    })
    message.value = stopped ? t('wk.rec.cancelled') : made ? t('wk.rec.done', { n: made }) : t('wk.rec.none')
  } catch (e) {
    problem.value = errorDetails(e)
  }
  busy.value = false
}
function close() {
  stopped = true
  emit('close')
}
onBeforeUnmount(() => (stopped = true))
</script>

<template>
  <el-dialog :model-value="true" :title="t('wk.rec.exportTitle')" width="min(560px, 94vw)" :close-on-click-modal="false" @close="close">
    <div class="stack" aria-live="polite">
      <p class="line">{{ t('wk.rec.holds') }}</p>
      <p class="line small muted">{{ t('wk.rec.part', { n: PART }) }}</p>
      <el-alert type="error" show-icon :closable="false" :title="t('wk.rec.warn')" />
      <el-checkbox v-model="agreed" :disabled="busy">{{ t('wk.rec.agree') }}</el-checkbox>
      <template v-if="busy">
        <el-progress :percentage="Math.min(100, Math.round((done / Math.max(total, 1)) * 100))" />
        <span class="small">{{ t('wk.rec.progress', { done, total }) }}</span>
      </template>
      <el-alert v-if="message" type="info" :closable="false" :title="message" />
      <el-alert v-if="problem" class="multiline" type="error" :closable="false" :title="problem" />
    </div>
    <template #footer>
      <el-button v-if="busy" @click="stopped = true">{{ t('wk.rec.cancel') }}</el-button>
      <el-button v-else @click="close">{{ t('common.close') }}</el-button>
      <el-button type="primary" :loading="busy" :disabled="!agreed" @click="start">{{ t('wk.rec.start') }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.line {
  margin: 0;
}
</style>
