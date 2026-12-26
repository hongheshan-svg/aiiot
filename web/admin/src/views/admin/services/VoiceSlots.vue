<script setup lang="ts">
// The speaker slots of a set-up whose vendor clones voices into them. Nothing
// is shown for any other set-up. There is nothing here to listen to.
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { api } from '@/api'
import type { Credential } from '@/api/admin'
import { errorText, fieldErrors } from '@/lib/errors'
import { useAsync } from '@/lib/useAsync'
import '@/i18n/admin'

const props = defineProps<{ credential: Credential; platform: boolean; editable: boolean }>()
const { t } = useI18n()
const { data } = useAsync(() => api.admin.voiceSlots(props.credential.id, props.platform))

const open = ref(false)
const text = ref('')
const problem = ref('')
const saving = ref(false)

function edit() {
  text.value = data.value?.speaker_ids.join('\n') ?? ''
  problem.value = ''
  open.value = true
}

async function save() {
  const ids = text.value.split(/[\s,，]+/).filter(Boolean)
  saving.value = true
  problem.value = ''
  try {
    data.value = await api.admin.setVoiceSlots(props.credential.id, ids, props.platform)
    ElMessage.success(t('common.saved'))
    open.value = false
  } catch (e) {
    problem.value = fieldErrors(e).speaker_ids ?? errorText(e)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <div v-if="data?.supported" class="slots">
    <span class="small muted">
      {{ t('adm.svc.slots.summary', { total: data.total, used: data.used, free: data.free }) }}
      <template v-if="data.spent"> · {{ t('adm.svc.slots.spent', { n: data.spent }) }}</template>
      <template v-if="data.retired"> · {{ t('adm.svc.slots.retired', { n: data.retired }) }}</template>
    </span>
    <el-button v-if="editable" size="small" link type="primary" @click="edit">{{ t('adm.svc.slots.edit') }}</el-button>
    <el-dialog v-model="open" :title="t('adm.svc.slots.title', { name: credential.name })" width="520">
      <p class="small muted">{{ t('adm.svc.slots.hint') }}</p>
      <el-input v-model="text" type="textarea" :rows="8" :aria-label="t('adm.svc.slots.edit')" />
      <p v-if="problem" class="small problem" role="alert">{{ problem }}</p>
      <template #footer>
        <el-button @click="open = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="save">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
.slots {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--s-s);
}
.problem {
  color: var(--tone-red);
}
</style>
