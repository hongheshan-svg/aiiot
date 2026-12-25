<script setup lang="ts">
// One service of a device: what it is, where it comes from, and a form to call it.
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { DeviceService, ThingService } from '@/api/types'
import { confirmDanger } from '@/lib/actions'
import { argumentFields, buildArguments, type Problem } from '@/lib/toolArguments'
import '@/i18n/admin'

const props = defineProps<{
  service: ThingService & Partial<Pick<DeviceService, 'origin'>>
  device: string
  disabled?: boolean
  /** Why the server refused the last call. */
  refused?: string
  /** What the device answered the last call. */
  answer?: unknown
}>()
const emit = defineEmits<{ invoke: [service: string, args: Record<string, unknown>] }>()
const { t } = useI18n()

const fields = computed(() => argumentFields(props.service.input_schema))
const draft = reactive<Record<string, unknown>>({})
const raw = ref('')
const problems = ref<Record<string, Problem>>({})
const said = (p: Problem | undefined) => (p ? t(`adm.tools.${p.key}`, { n: p.n ?? 0 }) : '')

async function call() {
  problems.value = {}
  let args: Record<string, unknown> = {}
  if (fields.value) {
    const built = buildArguments(fields.value, draft)
    problems.value = built.problems
    if (Object.keys(built.problems).length) return
    args = built.args
  } else if (raw.value.trim()) {
    try {
      const parsed: unknown = JSON.parse(raw.value)
      if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new SyntaxError()
      args = parsed as Record<string, unknown>
    } catch {
      problems.value = { '': { key: 'badJson' } }
      return
    }
  }
  const message = props.service.id === 'reboot' ? t('control.confirmReboot', { device: props.device }) : t('control.confirmInvoke', { name: props.service.name, device: props.device })
  if (!(await confirmDanger(message, t('control.invoke')))) return
  emit('invoke', props.service.id, args)
}
const shownAnswer = computed(() => (typeof props.answer === 'string' ? props.answer : JSON.stringify(props.answer, null, 2)))
</script>

<template>
  <div class="service">
    <div class="head">
      <div class="label">
        <strong>{{ service.name }}</strong>
        <span v-if="service.id !== service.name" class="tiny muted mono wrap-any">{{ service.id }}</span>
      </div>
      <span class="tags">
        <el-tag v-if="service.origin" type="info" size="small" disable-transitions>{{ t(`adm.tools.origin.${service.origin}`) }}</el-tag>
        <el-tag v-if="service.hidden" type="warning" size="small" disable-transitions>{{ t('adm.tools.hidden') }}</el-tag>
        <el-tag v-if="service.user_only" type="warning" size="small" disable-transitions>{{ t('adm.tools.userOnly') }}</el-tag>
      </span>
    </div>
    <p v-if="service.description" class="small muted">{{ service.description }}</p>
    <form class="arguments" @submit.prevent="call">
      <template v-if="fields">
        <label v-for="f in fields" :key="f.name" class="argument">
          <span class="small mono">{{ f.name }}<span v-if="f.required" class="problem" :title="t('adm.tools.required')"> *</span></span>
          <el-select v-if="f.kind === 'boolean' || f.kind === 'enum'" v-model="draft[f.name] as string" clearable :aria-label="f.name">
            <template v-if="f.kind === 'boolean'">
              <el-option :value="true" :label="t('common.on')" />
              <el-option :value="false" :label="t('common.off')" />
            </template>
            <el-option v-for="o in f.options" :key="o" :value="o" :label="String(o)" />
          </el-select>
          <el-input v-else v-model="draft[f.name] as string" :type="f.kind === 'json' ? 'textarea' : 'text'" :aria-label="f.name" :aria-required="f.required" />
          <span v-if="f.description" class="tiny muted">{{ f.description }}</span>
          <span v-if="problems[f.name]" class="small problem" role="alert">{{ said(problems[f.name]) }}</span>
        </label>
      </template>
      <el-input v-else v-model="raw" class="mono" :placeholder="t('adm.tools.rawArguments')" :aria-label="t('adm.tools.rawArguments')" />
      <p v-if="problems[''] || refused" class="small problem" role="alert">{{ said(problems['']) || refused }}</p>
      <div class="row">
        <span v-if="fields && !fields.length" class="small muted">{{ t('adm.tools.noArguments') }}</span>
        <span class="spacer" />
        <el-button native-type="submit" :disabled="disabled">{{ t('control.invoke') }}</el-button>
      </div>
    </form>
    <div v-if="answer !== undefined && answer !== null" class="small">
      <span class="muted">{{ t('adm.tools.lastAnswer') }}</span>
      <pre class="mono">{{ shownAnswer }}</pre>
    </div>
  </div>
</template>

<style scoped>
.service {
  padding: var(--s-s) 0;
}
.head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
  justify-content: space-between;
  gap: var(--s-s);
}
.label {
  display: flex;
  flex-direction: column;
}
.label strong {
  color: var(--c-ink);
  font-weight: 500;
}
.tags {
  display: flex;
  flex-wrap: wrap;
  gap: var(--s-xxs);
}
p {
  margin: var(--s-xxs) 0;
}
.arguments {
  display: flex;
  flex-direction: column;
  gap: var(--s-s);
  margin-top: var(--s-xs);
}
.argument {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.problem {
  color: var(--c-danger);
}
pre {
  overflow: auto;
  max-height: 200px;
  margin: var(--s-xxs) 0 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
</style>
