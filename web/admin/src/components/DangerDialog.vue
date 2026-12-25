<script setup lang="ts" generic="T">
// Something that cannot be taken back happens to one device. When an app user
// holds it, the dialog says from whom it is taken and what is lost, and asks for
// the device key to be typed.
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { errorDetails } from '@/lib/errors'
import { guarded } from '@/lib/guarded'
import '@/i18n/admin'

const props = defineProps<{
  title: string
  confirm: string
  /** What the action does, whoever holds the device. */
  intro: string
  deviceKey: string
  /** An app user is known to hold the device. */
  held: boolean
  /** The name of the gateway the device is held through, if it sits behind one. */
  gateway?: string
  /** May this account take a device from its holder? */
  mayTake: boolean
  run: (confirm: string | undefined, attempt: string) => Promise<T>
}>()
const emit = defineEmits<{ done: [result: T]; close: [] }>()
const { t } = useI18n()

const action = guarded(props.deviceKey, props.held, props.run)
const needsKey = ref(action.needsKey())
const typed = ref('')
const busy = ref(false)
const problem = ref('')
const blocked = computed(() => needsKey.value && !props.mayTake)
const ready = computed(() => !blocked.value && (!needsKey.value || typed.value === props.deviceKey))

async function submit() {
  if (!ready.value || busy.value) return
  busy.value = true
  problem.value = ''
  try {
    const answer = await action.submit(typed.value)
    if (answer.held) needsKey.value = true
    else emit('done', answer.result)
  } catch (e) {
    problem.value = errorDetails(e)
  }
  busy.value = false
}
</script>

<template>
  <el-dialog :model-value="true" :title="title" width="min(560px, 92vw)" :close-on-click-modal="false" @close="emit('close')">
    <div class="stack">
      <p class="intro">{{ intro }}</p>
      <template v-if="needsKey">
        <el-alert type="error" show-icon :closable="false" :title="t('adm.ops.heldTitle')">
          <p>{{ gateway ? t('adm.ops.heldThrough', { name: gateway }) : t('adm.ops.heldDirect') }}</p>
          <p>{{ t('adm.ops.lost') }}</p>
          <p>{{ t('adm.ops.kept') }}</p>
        </el-alert>
        <el-alert v-if="blocked" type="warning" show-icon :closable="false" :title="t('adm.ops.mayNotTake')" />
        <el-form v-else label-position="top" @submit.prevent="submit">
          <el-form-item :label="t('adm.ops.typeKey', { key: deviceKey })">
            <el-input v-model="typed" class="mono" autocomplete="off" spellcheck="false" :aria-label="t('adm.ops.typeKey', { key: deviceKey })" />
          </el-form-item>
        </el-form>
      </template>
      <el-alert v-if="problem" class="multiline" type="error" :closable="false" :title="problem" />
    </div>
    <template #footer>
      <el-button @click="emit('close')">{{ t('common.cancel') }}</el-button>
      <el-button type="danger" :loading="busy" :disabled="!ready" @click="submit">{{ confirm }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.intro,
p {
  margin: 0;
}
p + p {
  margin-top: var(--s-xs);
}
.multiline {
  white-space: pre-line;
}
</style>
