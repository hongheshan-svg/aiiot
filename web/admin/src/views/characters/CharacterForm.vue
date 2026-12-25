<script setup lang="ts">
import type { FormInstance, FormRules, UploadFile } from 'element-plus'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Agent, AgentInput, LlmProfile, Voice } from '@/api/types'
import { act } from '@/lib/actions'

const props = defineProps<{ agent: Agent | null; voices: Voice[]; llms: LlmProfile[] }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()

const form = ref<FormInstance>()
const model = reactive<AgentInput>({
  name: props.agent?.name ?? '',
  avatar_url: props.agent?.avatar_url ?? '',
  description: props.agent?.description ?? '',
  persona_prompt: props.agent?.persona_prompt ?? '',
  greeting: props.agent?.greeting ?? '',
  language: props.agent?.language ?? '',
  voice_id: props.agent?.voice_id ?? '',
  llm_profile_id: props.agent?.llm_profile_id ?? props.llms[0]?.id ?? '',
  memory_enabled: props.agent?.memory_enabled ?? true,
})

const languages = computed(() => [...new Set(props.voices.map((v) => v.language))])
// A character with a fixed language can only use a voice that speaks it.
const voices = computed(() => props.voices.filter((v) => !model.language || v.language === model.language))
watch(voices, (list) => {
  if (model.voice_id && !list.some((v) => v.id === model.voice_id)) model.voice_id = ''
})

const required = (message: string) => ({ required: true, whitespace: true, message, trigger: ['blur', 'change'] })
const rules = computed<FormRules>(() => ({
  name: [required(t('character.nameRequired'))],
  persona_prompt: [required(t('character.personaRequired'))],
  greeting: [{ max: 200, message: t('character.tooLong', { n: 200 }), trigger: 'change' }],
  voice_id: [{ required: true, message: t('character.voiceRequired'), trigger: 'change' }],
}))

const busy = ref(false)
function avatar(file: UploadFile) {
  if (!file.raw) return
  const reader = new FileReader()
  reader.onload = () => (model.avatar_url = String(reader.result))
  reader.readAsDataURL(file.raw)
}

async function save() {
  if (!(await form.value?.validate().catch(() => false))) return
  busy.value = true
  const ok = await act(
    () => (props.agent ? api.agents.update(props.agent.id, { ...model }) : api.agents.create({ ...model })),
    t('common.saved'),
  )
  busy.value = false
  if (ok) {
    emit('saved')
    emit('close')
  }
}
</script>

<template>
  <el-drawer :model-value="true" :title="t(agent ? 'character.edit' : 'character.new')" size="560px" @close="emit('close')">
    <el-form ref="form" :model="model" :rules="rules" label-position="top">
      <el-form-item :label="t('character.name')" prop="name">
        <el-input v-model="model.name" maxlength="32" show-word-limit />
      </el-form-item>
      <el-form-item :label="t('character.avatar')">
        <div class="row">
          <img v-if="model.avatar_url" :src="model.avatar_url" alt="" class="preview" />
          <el-upload :auto-upload="false" :show-file-list="false" accept="image/png,image/jpeg,image/webp" :on-change="avatar">
            <el-button>{{ t('character.chooseImage') }}</el-button>
          </el-upload>
          <el-button v-if="model.avatar_url" link type="danger" @click="model.avatar_url = ''">{{ t('common.delete') }}</el-button>
        </div>
      </el-form-item>
      <el-form-item :label="t('character.description')">
        <el-input v-model="model.description" maxlength="100" show-word-limit />
      </el-form-item>
      <el-form-item :label="t('character.persona')" prop="persona_prompt">
        <el-input v-model="model.persona_prompt" type="textarea" :autosize="{ minRows: 5, maxRows: 12 }" maxlength="2000" show-word-limit :placeholder="t('character.personaHint')" />
      </el-form-item>
      <el-form-item :label="t('character.greeting')" prop="greeting">
        <el-input v-model="model.greeting" type="textarea" :rows="2" maxlength="200" show-word-limit />
      </el-form-item>
      <el-form-item :label="t('character.language')">
        <el-select v-model="model.language" :empty-values="[null, undefined]">
          <el-option value="" :label="t('character.followDevice')" />
          <el-option v-for="l in languages" :key="l" :value="l" :label="t(`language.${l}`)" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('character.voice')" prop="voice_id">
        <el-select v-model="model.voice_id" :placeholder="t('character.voiceRequired')">
          <el-option v-for="v in voices" :key="v.id" :value="v.id" :label="`${v.name} · ${t(`language.${v.language}`)}`" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('character.model')">
        <el-select v-model="model.llm_profile_id">
          <el-option v-for="m in llms" :key="m.id" :value="m.id" :label="m.name" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('character.memory')">
        <el-switch v-model="model.memory_enabled" />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="emit('close')">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="busy" @click="save">{{ t('common.save') }}</el-button>
    </template>
  </el-drawer>
</template>

<style scoped>
.preview {
  width: 48px;
  height: 48px;
  border-radius: 50%;
  object-fit: cover;
}
</style>
