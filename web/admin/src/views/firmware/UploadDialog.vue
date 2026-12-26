<script setup lang="ts">
import type { UploadFile } from 'element-plus'
import { computed, onBeforeUnmount, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Firmware, FirmwareKind } from '@/api/firmware'
import { ApiError } from '@/api/services'
import type { Product } from '@/api/types'
import { firmwareError } from '@/lib/firmware'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import NotesEditor from './NotesEditor.vue'
import { written } from './notes'

const props = defineProps<{ products: Product[]; initialProduct: string }>()
const emit = defineEmits<{ done: [item: Firmware]; close: [] }>()
const { t } = useI18n()
const session = useSession()
const fmt = useFormat()
// Asked ahead, so that a file too large is not sent for nothing.
const limits = useAsync(() => api.firmware.limits())

const form = reactive({
  product_id: props.initialProduct || (props.products.length === 1 ? props.products[0]!.id : ''),
  version: '', kind: 'esp' as FirmwareKind, board_type: '', component: '', chip: '', min_version: '',
})
const notes = ref<Record<string, string>>(Object.fromEntries([session.context?.tenant.default_locale || 'en-US', 'en-US'].map((tag) => [tag, ''])))
const file = ref<File | null>(null)
const boards = computed(() => props.products.find((p) => p.id === form.product_id)?.board_types ?? [])

const share = ref<number | null>(null)
const problem = ref('')
let abort: AbortController | null = null
const busy = computed(() => share.value !== null)

const pick = (chosen: UploadFile) => (file.value = chosen.raw ?? null)

async function send() {
  if (busy.value) return
  problem.value = !form.product_id ? t('fw.upload.needProduct') : !form.version.trim() ? t('fw.upload.needVersion') : !file.value ? t('fw.upload.needFile') : ''
  const max = limits.data.value?.max_size
  if (!problem.value && max && file.value!.size > max) problem.value = `${t('fw.errors.tooLarge')} (${fmt.bytes(max)})`
  if (problem.value) return
  abort = new AbortController()
  share.value = 0
  try {
    const made = await api.firmware.upload(
      { ...form, version: form.version.trim(), file: file.value!, release_notes: written(notes.value) },
      { signal: abort.signal, onProgress: (s) => (share.value = s) },
    )
    emit('done', made)
  } catch (e) {
    problem.value = e instanceof ApiError && e.code === 'console.cancelled' ? t('fw.upload.cancelled') : firmwareError(e)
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
  <el-dialog :model-value="true" :title="t('fw.upload.title')" width="min(620px, 94vw)" :close-on-click-modal="false" @close="close">
    <el-form label-position="top" :disabled="busy" @submit.prevent="send">
      <el-form-item :label="t('fw.product')">
        <el-select v-model="form.product_id" :aria-label="t('fw.product')">
          <el-option v-for="p in products" :key="p.id" :value="p.id" :label="p.name" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('fw.upload.file')">
        <el-upload class="drop" drag :auto-upload="false" :show-file-list="false" :on-change="pick" :disabled="busy">
          <span class="wrap-any">{{ file ? file.name : t('fw.upload.drop') }}</span>
        </el-upload>
      </el-form-item>
      <div class="pair">
        <el-form-item :label="t('fw.version')">
          <el-input v-model="form.version" :aria-label="t('fw.version')" />
          <p class="hint">{{ t('fw.upload.versionHint') }}</p>
        </el-form-item>
        <el-form-item :label="t('fw.kind')">
          <el-select v-model="form.kind" :aria-label="t('fw.kind')">
            <el-option v-for="k in ['esp', 'binary']" :key="k" :value="k" :label="t(`fw.kinds.${k}`)" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('fw.board')">
          <el-select v-model="form.board_type" filterable allow-create clearable :placeholder="t('fw.allBoards')" :aria-label="t('fw.board')">
            <el-option v-for="b in boards" :key="b" :value="b" :label="b" />
          </el-select>
          <p class="hint">{{ t('fw.upload.boardHint') }}</p>
        </el-form-item>
        <el-form-item :label="t('fw.component')">
          <el-input v-model="form.component" :aria-label="t('fw.component')" />
          <p class="hint">{{ t('fw.upload.componentHint') }}</p>
        </el-form-item>
        <el-form-item :label="t('fw.chip')">
          <el-input v-model="form.chip" :aria-label="t('fw.chip')" />
          <p class="hint">{{ t('fw.upload.chipHint') }}</p>
        </el-form-item>
        <el-form-item :label="t('fw.minVersion')">
          <el-input v-model="form.min_version" :aria-label="t('fw.minVersion')" />
          <p class="hint">{{ t('fw.upload.minHint') }}</p>
        </el-form-item>
      </div>
      <NotesEditor v-model="notes" />
    </el-form>
    <div class="stack status" aria-live="polite">
      <template v-if="share !== null">
        <el-progress :percentage="Math.round(share * 100)" />
        <span class="small">{{ share < 1 ? t('fw.upload.sending', { percent: Math.round(share * 100) }) : t('fw.upload.processing') }}</span>
      </template>
      <el-alert v-if="problem" class="multiline" type="error" :closable="false" :title="problem" />
    </div>
    <template #footer>
      <el-button v-if="busy" @click="cancel">{{ t('fw.upload.cancel') }}</el-button>
      <el-button v-else @click="close">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="busy" @click="send">{{ t('fw.upload.send') }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.pair {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  column-gap: var(--s-m);
}
.drop {
  width: 100%;
}
.hint {
  margin: 4px 0 0;
  font-size: 12px;
  line-height: 1.4;
  color: var(--c-secondary);
}
.status {
  margin-top: var(--s-m);
}
</style>
