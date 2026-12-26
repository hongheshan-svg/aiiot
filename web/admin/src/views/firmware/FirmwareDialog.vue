<script setup lang="ts">
// One image: what the server read from it, its notes, and releasing or
// withdrawing it.
import { ElMessage } from 'element-plus'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Firmware } from '@/api/firmware'
import { act, confirmDanger } from '@/lib/actions'
import { firmwareError, firmwareTone } from '@/lib/firmware'
import { useFormat } from '@/lib/format'
import { useSession } from '@/stores/session'
import NotesEditor from './NotesEditor.vue'
import { written } from './notes'

const props = defineProps<{ item: Firmware; productName: string; fresh: boolean }>()
const emit = defineEmits<{ changed: [item: Firmware | null]; close: [] }>()
const { t } = useI18n()
const fmt = useFormat()
const session = useSession()
const manage = computed(() => session.can('firmware.manage'))

const editing = ref<Record<string, string> | null>(null)
const withdrawing = ref(false)
const typed = ref('')
const problem = ref('')
const busy = ref(false)

async function change(run: () => Promise<Firmware | null>, success: string) {
  busy.value = true
  problem.value = ''
  try {
    const next = await run()
    ElMessage.success(success)
    emit('changed', next)
    if (!next) emit('close')
    editing.value = null
    withdrawing.value = false
  } catch (e) {
    problem.value = firmwareError(e)
  }
  busy.value = false
}

const saveNotes = () => change(() => api.firmware.setNotes(props.item.id, written(editing.value!)), t('fw.saved'))
const release = () => change(() => api.firmware.release(props.item.id), t('fw.released'))
const withdraw = () => change(() => api.firmware.withdraw(props.item.id), t('fw.withdrawn'))
async function remove() {
  if (!(await confirmDanger(t('fw.deleteConfirm', { version: props.item.version }), t('fw.deleteDraft')))) return
  if (await act(() => api.firmware.remove(props.item.id), t('fw.deleted'))) {
    emit('changed', null)
    emit('close')
  }
}
</script>

<template>
  <el-dialog :model-value="true" :title="`${productName} · ${item.version}`" width="min(640px, 94vw)" @close="emit('close')">
    <div class="stack">
      <el-alert v-if="fresh" type="success" show-icon :closable="false" :title="t('fw.upload.read')" />
      <dl class="facts">
        <dt>{{ t('fw.state') }}</dt>
        <dd><el-tag :type="firmwareTone[item.status]" disable-transitions>{{ t(`fw.status.${item.status}`) }}</el-tag></dd>
        <dt>{{ t('fw.version') }}</dt>
        <dd class="num">{{ item.version }}</dd>
        <dt>{{ t('fw.kind') }}</dt>
        <dd>{{ t(`fw.kinds.${item.kind}`) }}</dd>
        <dt>{{ t('fw.chip') }}</dt>
        <dd>{{ item.chip || '—' }}</dd>
        <dt>{{ t('fw.project') }}</dt>
        <dd class="wrap-any">{{ item.project_name || '—' }}</dd>
        <dt>{{ t('fw.board') }}</dt>
        <dd>{{ item.board_type || t('fw.allBoards') }}</dd>
        <dt>{{ t('fw.component') }}</dt>
        <dd>{{ item.component || t('fw.mainComponent') }}</dd>
        <dt>{{ t('fw.minVersion') }}</dt>
        <dd>{{ item.min_version || '—' }}</dd>
        <dt>{{ t('fw.size') }}</dt>
        <dd class="num">{{ fmt.bytes(item.size) }}</dd>
        <dt>{{ t('fw.checksum') }}</dt>
        <dd class="mono small wrap-any">{{ item.sha256 }}</dd>
        <dt>{{ t('fw.uploaded') }}</dt>
        <dd>{{ fmt.dateTime(item.created_at) }}</dd>
        <template v-if="!editing">
          <template v-for="(text, lang) in item.release_notes" :key="lang">
            <dt>{{ t('fw.notesFor', { lang }) }}</dt>
            <dd :lang="String(lang)" class="notes">{{ text }}</dd>
          </template>
          <template v-if="!Object.keys(item.release_notes).length">
            <dt>{{ t('fw.notes') }}</dt>
            <dd>{{ t('fw.noNotes') }}</dd>
          </template>
        </template>
      </dl>
      <el-form v-if="editing" label-position="top" @submit.prevent="saveNotes">
        <NotesEditor v-model="editing" />
        <div class="row">
          <el-button type="primary" :loading="busy" @click="saveNotes">{{ t('common.save') }}</el-button>
          <el-button @click="editing = null">{{ t('common.cancel') }}</el-button>
        </div>
      </el-form>
      <el-alert v-if="item.status === 'draft' && manage" type="info" :closable="false" :title="t('fw.releaseNote')" />
      <section v-if="withdrawing" class="stack">
        <el-alert type="error" show-icon :closable="false" :title="t('fw.withdrawTitle', { version: item.version })">{{ t('fw.withdrawNote') }}</el-alert>
        <el-form label-position="top" @submit.prevent="typed === item.version && withdraw()">
          <el-form-item :label="t('fw.typeVersion', { version: item.version })">
            <el-input v-model="typed" autocomplete="off" spellcheck="false" :aria-label="t('fw.typeVersion', { version: item.version })" />
          </el-form-item>
        </el-form>
        <div class="row">
          <el-button type="danger" :loading="busy" :disabled="typed !== item.version" @click="withdraw">{{ t('fw.withdraw') }}</el-button>
          <el-button @click="withdrawing = false">{{ t('common.cancel') }}</el-button>
        </div>
      </section>
      <el-alert v-if="problem" class="multiline" type="error" :closable="false" :title="problem" />
    </div>
    <template #footer>
      <template v-if="manage && !editing && !withdrawing">
        <el-button v-if="item.status === 'draft'" type="danger" plain @click="remove">{{ t('fw.deleteDraft') }}</el-button>
        <el-button v-if="item.status === 'released'" type="danger" plain @click="withdrawing = true">{{ t('fw.withdraw') }}</el-button>
        <el-button @click="editing = { ...item.release_notes }">{{ t('fw.editNotes') }}</el-button>
        <el-button v-if="item.status === 'draft'" type="primary" :loading="busy" @click="release">{{ t('fw.release') }}</el-button>
      </template>
      <el-button @click="emit('close')">{{ fresh && item.status === 'draft' ? t('fw.upload.later') : t('common.close') }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.notes {
  white-space: pre-line;
}
</style>
