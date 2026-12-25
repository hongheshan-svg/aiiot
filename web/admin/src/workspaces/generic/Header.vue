<script setup lang="ts">
import { ElMessage } from 'element-plus'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import KeyReadings from '@/components/KeyReadings.vue'
import { keyProperties, mainSwitch } from '@/derive/model'
import { act, confirmDanger } from '@/lib/actions'
import type { HeaderProps } from '../types'

const props = defineProps<HeaderProps>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()

const toggle = computed(() => mainSwitch(props.product))
const shown = computed(() => keyProperties(props.product).filter((p) => p.id !== toggle.value?.id))
const on = computed(() => (toggle.value ? props.summary?.values[toggle.value.id]?.value : null))

async function flip() {
  const next = !on.value
  const value = t(next ? 'common.on' : 'common.off')
  if (!(await confirmDanger(t('ws.generic.confirmSwitch', { device: props.device.name, name: toggle.value!.name, value }), t('control.send')))) return
  let queued = false
  if (await act(async () => (queued = (await api.devices.setProperty(props.device.id, toggle.value!.id, String(next))).state === 'queued'))) {
    ElMessage.success(t(queued ? 'control.queued' : 'control.done'))
    emit('changed')
  }
}
</script>

<template>
  <section v-if="toggle || shown.length" class="card head">
    <div v-if="toggle" class="toggle">
      <span class="small muted">{{ toggle.name }}</span>
      <strong>{{ on === true ? t('common.on') : on === false ? t('common.off') : '—' }}</strong>
      <el-button :disabled="preview || device.status !== 'active'" @click="flip">{{ t(on ? 'ws.generic.switchOff' : 'ws.generic.switchOn') }}</el-button>
    </div>
    <KeyReadings :properties="shown" :values="summary?.values ?? {}" />
  </section>
</template>

<style scoped>
.head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--s-xxl) 48px;
}
.toggle {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: var(--s-xxs);
  min-width: 120px;
}
strong {
  font-size: 30px;
  line-height: 38px;
  color: var(--c-ink);
}
</style>
