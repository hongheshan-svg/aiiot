<script setup lang="ts">
// One sentence through the recogniser, the model and the synthesiser that a
// device would use. Nothing of it is kept as a conversation.
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { ServiceKind, ServiceTryResult } from '@/api/admin'
import { errorDetails } from '@/lib/errors'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import RecordButton from './RecordButton.vue'

const props = defineProps<{ title: (kind: ServiceKind, provider: string) => string }>()
const { t } = useI18n()
const fmt = useFormat()
const session = useSession()

const { data: roles } = useAsync(async () => (session.can('agent.read') ? (await api.admin.templates({ limit: 100 })).items : []))
const role = ref('')
const sentence = ref('')
const audio = ref('')
const result = ref<ServiceTryResult | null>(null)
const problem = ref('')
const running = ref(false)

async function run() {
  result.value = null
  problem.value = ''
  if (!sentence.value.trim() && !audio.value) return void (problem.value = t('adm.svc.try.empty'))
  running.value = true
  try {
    result.value = await api.admin.tryConversation({
      agent_id: role.value || undefined,
      text: audio.value ? undefined : sentence.value.trim(),
      audio: audio.value || undefined,
    })
  } catch (e) {
    problem.value = errorDetails(e)
  } finally {
    running.value = false
  }
}
</script>

<template>
  <section class="card">
    <div class="card-head"><h2>{{ t('adm.svc.try.title') }}</h2></div>
    <p class="small muted">{{ t('adm.svc.try.note') }}</p>
    <div class="stack">
      <el-select v-model="role" clearable :aria-label="t('adm.svc.try.role')" :placeholder="t('adm.svc.try.role')">
        <el-option v-for="a in roles ?? []" :key="a.id" :value="a.id" :label="a.name" />
      </el-select>
      <el-input v-model="sentence" :maxlength="500" :disabled="!!audio" :aria-label="t('adm.svc.try.sentence')" :placeholder="t('adm.svc.try.sentence')" @keyup.enter="run" />
      <RecordButton v-model="audio" />
      <div><el-button type="primary" :loading="running" @click="run">{{ t('adm.svc.try.run') }}</el-button></div>
      <p v-if="problem" class="problem" role="alert">{{ problem }}</p>
      <div v-if="result" class="stack" role="status">
        <el-alert v-if="result.too_slow" type="warning" :closable="false" show-icon :title="t('adm.svc.try.tooSlow')" />
        <el-table :data="result.stages">
          <el-table-column :label="t('adm.svc.try.stage')" min-width="130">
            <template #default="{ row }">{{ t(`adm.svc.kinds.${row.stage}`) }}</template>
          </el-table-column>
          <el-table-column :label="t('adm.svc.providedBy')" min-width="130">
            <template #default="{ row }">{{ row.source === 'platform' ? t('adm.svc.sources.platform') : row.provider ? props.title(row.stage, row.provider) : '—' }}</template>
          </el-table-column>
          <el-table-column :label="t('adm.svc.try.time')" width="120" align="right">
            <template #default="{ row }">
              <span class="num">{{ fmt.number(row.duration_ms) }} ms</span>
              <div v-if="row.first_ms" class="small muted">{{ t('adm.svc.try.first', { ms: fmt.number(row.first_ms) }) }}</div>
              <el-tag v-if="row.too_slow" type="warning" disable-transitions>{{ t('adm.svc.tooSlowTag') }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('adm.status')" min-width="160">
            <template #default="{ row }">
              <el-tag v-if="row.ok" type="success" disable-transitions>{{ t('adm.svc.states.ok') }}</el-tag>
              <template v-else>
                <el-tag type="danger" disable-transitions>{{ t(`adm.svc.reasons.${row.reason || 'failed'}`) }}</el-tag>
                <span v-if="row.message" class="small muted">{{ row.message }}</span>
              </template>
            </template>
          </el-table-column>
        </el-table>
        <p v-if="result.heard"><span class="muted">{{ t('adm.svc.heard') }}</span>{{ result.heard }}</p>
        <p v-if="result.reply"><span class="muted">{{ t('adm.svc.try.reply') }}</span>{{ result.reply }}</p>
        <audio v-if="result.audio" controls :src="`data:audio/wav;base64,${result.audio}`" />
      </div>
    </div>
  </section>
</template>

<style scoped>
.problem {
  color: var(--tone-red);
  white-space: pre-line;
}
audio {
  max-width: 100%;
}
</style>
