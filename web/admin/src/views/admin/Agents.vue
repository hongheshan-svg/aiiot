<script setup lang="ts">
// Character templates and the preset voices they can use.
import { reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { api } from '@/api'
import type { AgentTemplate, TemplateInput } from '@/api/admin'
import { ApiError } from '@/api/services'
import AsyncState from '@/components/AsyncState.vue'
import CursorPager from '@/components/CursorPager.vue'
import Denied from '@/components/Denied.vue'
import PageHeader from '@/components/PageHeader.vue'
import { act, confirmDanger } from '@/lib/actions'
import { errorText, fieldErrors } from '@/lib/errors'
import { useAsync } from '@/lib/useAsync'
import { useCursorPage } from '@/lib/useCursorPage'
import { useSession } from '@/stores/session'
import '@/i18n/admin'

defineOptions({ inheritAttrs: false })
const { t } = useI18n()
const session = useSession()

const tab = ref('templates')
const list = useCursorPage((cursor) => api.admin.templates({ cursor }))
const { loading, error, reload, items, number, hasNext } = list
const voices = useAsync(() => api.admin.voices())
const voiceName = (id: string | null) => (id ? (voices.data.value?.find((v) => v.id === id)?.name ?? id) : t('adm.agent.defaultVoice'))

const blank = (): Required<TemplateInput> => ({ name: '', persona_prompt: '', avatar_url: '', description: '', greeting: '', language: '', memory_enabled: true, voice_id: '', wake_reply: true, instant_reply: true })
const form = reactive(blank())
const editing = ref('')
const open = ref(false)
const errors = ref<Record<string, string>>({})
const problem = ref('')

function edit(a: AgentTemplate | null) {
  Object.assign(form, blank())
  if (a) for (const key of Object.keys(form) as (keyof TemplateInput)[]) Object.assign(form, { [key]: a[key] ?? blank()[key] })
  editing.value = a?.id ?? ''
  errors.value = {}
  problem.value = ''
  open.value = true
}

async function save() {
  errors.value = {}
  problem.value = ''
  if (!form.name.trim()) errors.value.name = t('adm.agent.nameRequired')
  if (!form.persona_prompt.trim()) errors.value.persona_prompt = t('adm.agent.personaRequired')
  if (Object.keys(errors.value).length) return
  try {
    if (editing.value) await api.admin.updateTemplate(editing.value, { ...form })
    else await api.admin.createTemplate({ ...form })
    ElMessage.success(t('common.saved'))
    open.value = false
    await reload()
  } catch (e) {
    errors.value = fieldErrors(e)
    if (e instanceof ApiError && e.code === 'agent.voice_unavailable') errors.value.voice_id = errorText(e)
    problem.value = errorText(e)
  }
}

async function remove(a: AgentTemplate) {
  if (!(await confirmDanger(t('adm.agent.confirmDelete', { name: a.name }), t('common.delete')))) return
  if (await act(() => api.admin.removeTemplate(a.id), t('adm.agent.deleted'))) await reload()
}
</script>

<template>
  <PageHeader :title="t('nav.agents')" :subtitle="t('adm.agent.subtitle')">
    <el-button v-if="session.can('agent.manage')" type="primary" @click="edit(null)">{{ t('adm.agent.add') }}</el-button>
  </PageHeader>
  <Denied v-if="!session.can('agent.read')" />
  <el-tabs v-else v-model="tab">
    <el-tab-pane name="templates" :label="t('adm.agent.tabs.templates')">
      <section class="card">
        <AsyncState :loading="loading" :error="error" :empty="!items.length" :empty-text="t('adm.agent.empty')" @retry="reload">
          <el-table :data="items">
            <el-table-column :label="t('adm.agent.name')" min-width="150" prop="name" />
            <el-table-column :label="t('adm.agent.persona')" min-width="300">
              <template #default="{ row }"><span class="clamp">{{ row.persona_prompt }}</span></template>
            </el-table-column>
            <el-table-column :label="t('adm.agent.language')" min-width="120">
              <template #default="{ row }">{{ row.language || t('adm.agent.followDevice') }}</template>
            </el-table-column>
            <el-table-column :label="t('adm.agent.voice')" min-width="130">
              <template #default="{ row }">{{ voiceName(row.voice_id) }}</template>
            </el-table-column>
            <el-table-column v-if="session.can('agent.manage')" min-width="160" align="right">
              <template #default="{ row }">
                <el-button size="small" @click="edit(row as AgentTemplate)">{{ t('common.edit') }}</el-button>
                <el-button size="small" type="danger" plain @click="remove(row as AgentTemplate)">{{ t('common.delete') }}</el-button>
              </template>
            </el-table-column>
          </el-table>
          <CursorPager :number="number" :has-next="hasNext" @previous="list.previous" @next="list.next" />
        </AsyncState>
      </section>
    </el-tab-pane>
    <el-tab-pane name="voices" :label="t('adm.agent.tabs.voices')">
      <section class="card">
        <AsyncState :loading="voices.loading.value" :error="voices.error.value" :empty="!voices.data.value?.length" :empty-text="t('adm.agent.noVoices')" @retry="voices.reload">
          <el-table :data="voices.data.value">
            <el-table-column :label="t('adm.agent.voiceName')" min-width="160" prop="name" />
            <el-table-column :label="t('adm.agent.language')" min-width="100" prop="language" />
            <el-table-column :label="t('adm.agent.gender')" min-width="100">
              <template #default="{ row }">{{ row.gender ? t(`adm.agent.genders.${row.gender}`) : '' }}</template>
            </el-table-column>
            <el-table-column :label="t('adm.agent.tags')" min-width="160">
              <template #default="{ row }">{{ row.tags.join(t('common.listSeparator')) || '—' }}</template>
            </el-table-column>
            <el-table-column :label="t('adm.agent.sample')" min-width="240">
              <template #default="{ row }">
                <audio v-if="row.sample_url.startsWith('https://')" controls preload="none" :src="row.sample_url" :aria-label="`${t('adm.agent.sample')} ${row.name}`" />
                <span v-else class="muted">{{ t('adm.none') }}</span>
              </template>
            </el-table-column>
          </el-table>
        </AsyncState>
      </section>
    </el-tab-pane>
  </el-tabs>

  <el-dialog v-model="open" :title="t(editing ? 'adm.agent.edit' : 'adm.agent.add')" width="640">
    <el-form label-position="top" @submit.prevent="save">
      <el-alert v-if="problem" type="error" :title="problem" :closable="false" show-icon />
      <el-form-item :label="t('adm.agent.name')" :error="errors.name"><el-input v-model="form.name" maxlength="24" show-word-limit /></el-form-item>
      <el-form-item :label="t('adm.agent.persona')" :error="errors.persona_prompt">
        <el-input v-model="form.persona_prompt" type="textarea" :rows="5" maxlength="2000" show-word-limit />
      </el-form-item>
      <el-form-item :label="t('adm.agent.description')" :error="errors.description"><el-input v-model="form.description" maxlength="100" /></el-form-item>
      <el-form-item :label="t('adm.agent.greeting')" :error="errors.greeting"><el-input v-model="form.greeting" maxlength="200" /></el-form-item>
      <el-form-item :label="t('adm.agent.language')" :error="errors.language">
        <el-select v-model="form.language" filterable allow-create :empty-values="[null, undefined]">
          <el-option value="" :label="t('adm.agent.followDevice')" />
          <el-option v-for="l in ['zh-CN', 'en-US', 'ja-JP']" :key="l" :value="l" :label="l" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('adm.agent.voice')" :error="errors.voice_id">
        <el-select v-model="form.voice_id" filterable :empty-values="[null, undefined]">
          <el-option value="" :label="t('adm.agent.defaultVoice')" />
          <el-option v-for="v in voices.data.value ?? []" :key="v.id" :value="v.id" :label="`${v.name} · ${v.language}`" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('adm.agent.avatar')" :error="errors.avatar_url"><el-input v-model="form.avatar_url" /></el-form-item>
      <el-form-item><el-checkbox v-model="form.memory_enabled">{{ t('adm.agent.memory') }}</el-checkbox></el-form-item>
      <el-form-item :error="errors.wake_reply">
        <el-checkbox v-model="form.wake_reply">{{ t('adm.agent.wakeReply') }}</el-checkbox>
        <p class="small muted hint">{{ t('adm.agent.wakeReplyHint') }}</p>
      </el-form-item>
      <el-form-item :error="errors.instant_reply">
        <el-checkbox v-model="form.instant_reply">{{ t('adm.agent.instantReply') }}</el-checkbox>
        <p class="small muted hint">{{ t('adm.agent.instantReplyHint') }}</p>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="open = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" @click="save">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.hint {
  width: 100%;
  margin: 0;
  line-height: 1.5;
}
.clamp {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}
</style>
