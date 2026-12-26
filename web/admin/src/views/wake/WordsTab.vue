<script setup lang="ts">
// The words of a product and their model versions.
import { ElMessage } from 'element-plus'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { WakeModel, WakeWord } from '@/api/wake'
import type { Product } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import { act, confirmDanger } from '@/lib/actions'
import { errorDetails } from '@/lib/errors'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import ModelFileDialog from './ModelFileDialog.vue'

const props = defineProps<{ product: Product }>()
const { t } = useI18n()
const fmt = useFormat()
const session = useSession()
const manageWords = computed(() => session.can('product.manage'))
const manageModels = computed(() => session.can('firmware.manage'))

const { data, loading, error, reload, refresh } = useAsync(async () => {
  const [words, settings] = await Promise.all([api.wake.words(props.product.id), api.wake.settings(props.product.id)])
  return { words, inUse: settings.model_id }
})

const tone = { draft: 'warning', released: 'success', withdrawn: 'info' } as const
const size = (m: WakeModel) => (m.size ? (m.size < 1048576 ? `${Math.ceil(m.size / 1024)} KB` : fmt.bytes(m.size)) : t('wk.model.noFile'))

type Dialog = 'word' | 'model' | 'notes' | 'withdraw'
const dialog = ref<Dialog | null>(null)
const problem = ref('')
const word = reactive({ text: '', language: '' })
const model = reactive({ version: '', engine: 'microwakeword', chip: 'esp32s3', notes: '' })
const chosenWord = ref('')
const chosen = ref<WakeModel | null>(null)
const typed = ref('')
const file = ref<WakeModel | null>(null)

function show(what: Dialog) {
  problem.value = ''
  dialog.value = what
}
function addWord() {
  Object.assign(word, { text: '', language: session.context?.tenant.default_locale || 'en-US' })
  show('word')
}
function addModel(w: WakeWord) {
  chosenWord.value = w.id
  Object.assign(model, { version: '', notes: '' })
  show('model')
}
function editNotes(m: WakeModel) {
  chosen.value = m
  model.notes = m.notes
  show('notes')
}
function withdrawing(m: WakeModel) {
  chosen.value = m
  typed.value = ''
  show('withdraw')
}

function validLanguage(tag: string): boolean {
  try {
    return !!new Intl.Locale(tag).language
  } catch {
    return false
  }
}
const NAME = /^[a-z0-9][a-z0-9_]{0,31}$/

async function submit() {
  problem.value = ''
  let run: () => Promise<unknown>
  let done = t('wk.model.saved')
  if (dialog.value === 'word') {
    if (!word.text.trim()) return void (problem.value = t('wk.words.needText'))
    if (!validLanguage(word.language.trim())) return void (problem.value = t('wk.words.badLanguage'))
    run = () => api.wake.addWord(props.product.id, { text: word.text.trim(), language: word.language.trim() })
    done = t('wk.words.added')
  } else if (dialog.value === 'model') {
    if (!/^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$/.test(model.version)) return void (problem.value = t('wk.model.badVersion'))
    if (!NAME.test(model.engine) || !NAME.test(model.chip)) return void (problem.value = t('wk.model.badName'))
    run = () => api.wake.addModel(chosenWord.value, { ...model })
    done = t('wk.words.added')
  } else if (dialog.value === 'notes') {
    run = () => api.wake.updateModel(chosen.value!.id, { notes: model.notes })
  } else {
    if (typed.value !== chosen.value!.version) return
    run = () => api.wake.updateModel(chosen.value!.id, { state: 'withdrawn' })
    done = t('wk.model.withdrawn')
  }
  try {
    await run()
    ElMessage.success(done)
    dialog.value = null
    await refresh()
  } catch (e) {
    problem.value = errorDetails(e)
  }
}

async function setStatus(w: WakeWord) {
  const status = w.status === 'active' ? 'retired' : 'active'
  if (status === 'retired' && !(await confirmDanger(t('wk.words.retireConfirm', { word: w.text }), t('wk.words.retire')))) return
  if (await act(() => api.wake.setWordStatus(w.id, status), t('wk.model.saved'))) await refresh()
}
async function release(m: WakeModel) {
  if (!(await confirmDanger(t('wk.model.releaseConfirm', { version: m.version }), t('wk.model.release')))) return
  if (await act(() => api.wake.updateModel(m.id, { state: 'released' }), t('wk.model.released'))) await refresh()
}
async function uploaded() {
  file.value = null
  ElMessage.success(t('wk.model.uploaded'))
  await refresh()
}
const title = computed(() =>
  dialog.value === 'word' ? t('wk.words.add')
  : dialog.value === 'model' ? t('wk.model.add')
  : dialog.value === 'notes' ? t('wk.model.editNotes')
  : t('wk.model.withdrawTitle', { version: chosen.value?.version ?? '' }),
)
</script>

<template>
  <div class="stack">
    <el-alert type="warning" show-icon :closable="false" :title="t('wk.delivery')" />
    <div v-if="manageWords" class="row">
      <span class="spacer" />
      <el-button type="primary" @click="addWord">{{ t('wk.words.add') }}</el-button>
    </div>
    <AsyncState :loading="loading && !data" :error="error" :empty="!data?.words.length" :empty-text="t('wk.words.empty')" :class="{ card: !data?.words.length }" @retry="reload">
      <section v-for="w in data?.words ?? []" :key="w.id" class="card">
        <div class="card-head wrap">
          <h2 :lang="w.language">{{ w.text }}</h2>
          <span class="muted small">{{ w.language }}</span>
          <el-tag :type="w.status === 'active' ? 'success' : 'info'" disable-transitions>{{ t(`wk.words.status.${w.status}`) }}</el-tag>
          <span class="spacer" />
          <el-button v-if="manageWords" size="small" @click="setStatus(w)">{{ t(w.status === 'active' ? 'wk.words.retire' : 'wk.words.restore') }}</el-button>
          <el-button v-if="manageModels" size="small" @click="addModel(w)">{{ t('wk.model.add') }}</el-button>
        </div>
        <p v-if="!w.models.length" class="muted">{{ t('wk.words.noModels') }}</p>
        <el-table v-else :data="w.models" row-key="id">
          <el-table-column :label="t('wk.model.version')" min-width="90">
            <template #default="{ row }"><strong class="num">{{ row.version }}</strong></template>
          </el-table-column>
          <el-table-column :label="t('wk.model.state')" min-width="170">
            <template #default="{ row }">
              <el-tag v-if="row.state" :type="tone[row.state as WakeModel['state']]" disable-transitions>{{ t(`wk.model.states.${row.state}`) }}</el-tag>
              <el-tag v-if="row.id && row.id === data?.inUse" class="used" disable-transitions>{{ t('wk.model.inUse') }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('wk.model.engine')" prop="engine" min-width="140" />
          <el-table-column :label="t('wk.model.chip')" prop="chip" min-width="90" />
          <el-table-column :label="t('wk.model.size')" min-width="100">
            <template #default="{ row }"><span class="num">{{ row.id ? size(row as WakeModel) : '' }}</span></template>
          </el-table-column>
          <el-table-column :label="t('wk.model.checksum')" min-width="130">
            <template #default="{ row }"><span class="mono small" :title="row.sha256">{{ row.sha256 ? `${row.sha256.slice(0, 12)}…` : '—' }}</span></template>
          </el-table-column>
          <el-table-column :label="t('wk.model.notes')" min-width="180">
            <template #default="{ row }"><span class="small wrap-any">{{ row.notes || '—' }}</span></template>
          </el-table-column>
          <el-table-column v-if="manageModels" :label="t('wk.model.actions')" min-width="280">
            <template #default="{ row }">
              <template v-if="row.id">
                <el-button v-if="row.state === 'draft'" link type="primary" @click="file = row as WakeModel">{{ t(row.size ? 'wk.model.replace' : 'wk.model.upload') }}</el-button>
                <el-button v-if="row.state === 'draft' && row.size" link type="primary" @click="release(row as WakeModel)">{{ t('wk.model.release') }}</el-button>
                <el-button link @click="editNotes(row as WakeModel)">{{ t('wk.model.editNotes') }}</el-button>
                <el-button v-if="row.state !== 'withdrawn'" link type="danger" @click="withdrawing(row as WakeModel)">{{ t('wk.model.withdraw') }}</el-button>
              </template>
            </template>
          </el-table-column>
        </el-table>
      </section>
    </AsyncState>

    <el-dialog :model-value="!!dialog" :title="title" width="min(520px, 94vw)" :close-on-click-modal="false" @close="dialog = null">
      <el-form label-position="top" @submit.prevent="submit">
        <template v-if="dialog === 'word'">
          <el-form-item :label="t('wk.words.text')"><el-input v-model="word.text" maxlength="32" :aria-label="t('wk.words.text')" /></el-form-item>
          <el-form-item :label="t('wk.words.language')"><el-input v-model="word.language" :placeholder="t('wk.words.languageHint')" :aria-label="t('wk.words.language')" /></el-form-item>
          <p class="muted small">{{ t('wk.words.fixed') }}</p>
        </template>
        <template v-else-if="dialog === 'model'">
          <el-form-item :label="t('wk.model.version')"><el-input v-model="model.version" :aria-label="t('wk.model.version')" /></el-form-item>
          <el-form-item :label="t('wk.model.engine')">
            <el-select v-model="model.engine" filterable allow-create :aria-label="t('wk.model.engine')">
              <el-option v-for="e in ['microwakeword', 'multinet_assets']" :key="e" :value="e" :label="e" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('wk.model.chip')"><el-input v-model="model.chip" :aria-label="t('wk.model.chip')" /></el-form-item>
          <el-form-item :label="t('wk.model.notes')"><el-input v-model="model.notes" type="textarea" maxlength="2000" :aria-label="t('wk.model.notes')" /></el-form-item>
        </template>
        <el-form-item v-else-if="dialog === 'notes'" :label="t('wk.model.notes')">
          <el-input v-model="model.notes" type="textarea" :autosize="{ minRows: 3 }" maxlength="2000" :aria-label="t('wk.model.notes')" />
        </el-form-item>
        <template v-else-if="dialog === 'withdraw' && chosen">
          <el-alert class="gap" type="error" show-icon :closable="false" :title="t('wk.model.withdrawNote')" />
          <el-form-item :label="t('wk.model.typeVersion', { version: chosen.version })">
            <el-input v-model="typed" autocomplete="off" spellcheck="false" :aria-label="t('wk.model.typeVersion', { version: chosen.version })" />
          </el-form-item>
        </template>
      </el-form>
      <el-alert v-if="problem" class="multiline" type="error" :closable="false" :title="problem" />
      <template #footer>
        <el-button @click="dialog = null">{{ t('common.cancel') }}</el-button>
        <el-button v-if="dialog === 'withdraw'" type="danger" :disabled="typed !== chosen?.version" @click="submit">{{ t('wk.model.withdraw') }}</el-button>
        <el-button v-else type="primary" @click="submit">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>
    <ModelFileDialog v-if="file" :model="file" @done="uploaded" @close="file = null" />
  </div>
</template>

<style scoped>
.wrap {
  flex-wrap: wrap;
  gap: var(--s-s);
}
section + section {
  margin-top: var(--s-m);
}
.used {
  margin-left: var(--s-xs);
}
.gap {
  margin-bottom: var(--s-m);
}
</style>
