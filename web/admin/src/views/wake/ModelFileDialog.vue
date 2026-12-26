<script setup lang="ts">
import type { UploadFile } from 'element-plus'
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import { ApiError } from '@/api/services'
import type { WakeModel } from '@/api/wake'
import { errorDetails } from '@/lib/errors'

const props = defineProps<{ model: WakeModel }>()
const emit = defineEmits<{ done: []; close: [] }>()
const { t } = useI18n()

const file = ref<File | null>(null)
const share = ref<number | null>(null)
const problem = ref('')
const busy = computed(() => share.value !== null)
let abort: AbortController | null = null
const pick = (chosen: UploadFile) => (file.value = chosen.raw ?? null)

async function send() {
  if (busy.value) return
  problem.value = file.value ? '' : t('wk.model.needFile')
  if (!file.value) return
  abort = new AbortController()
  share.value = 0
  try {
    await api.wake.uploadModel(props.model.id, file.value, { signal: abort.signal, onProgress: (s) => (share.value = s) })
    emit('done')
  } catch (e) {
    problem.value = e instanceof ApiError && e.code === 'console.cancelled' ? t('wk.model.cancelled') : errorDetails(e)
  }
  share.value = null
}
const cancel = () => abort?.abort()
function close() {
  cancel()
  emit('close')
}
onBeforeUnmount(cancel)
</script>

<template>
  <el-dialog :model-value="true" :title="t('wk.model.uploadTitle', { version: model.version })" width="min(520px, 94vw)" :close-on-click-modal="false" @close="close">
    <div class="stack" aria-live="polite">
      <el-upload class="drop" drag :auto-upload="false" :show-file-list="false" :on-change="pick" :disabled="busy">
        <span class="wrap-any">{{ file ? file.name : t('wk.model.drop') }}</span>
      </el-upload>
      <template v-if="share !== null">
        <el-progress :percentage="Math.round(share * 100)" />
        <span class="small">{{ t('wk.model.sending', { percent: Math.round(share * 100) }) }}</span>
      </template>
      <el-alert v-if="problem" class="multiline" type="error" :closable="false" :title="problem" />
    </div>
    <template #footer>
      <el-button v-if="busy" @click="cancel">{{ t('wk.model.cancel') }}</el-button>
      <el-button v-else @click="close">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="busy" @click="send">{{ t('wk.model.send') }}</el-button>
    </template>
  </el-dialog>
</template>
