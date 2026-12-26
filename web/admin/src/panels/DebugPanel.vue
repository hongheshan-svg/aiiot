<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import { act } from '@/lib/actions'
import MessageStream from './MessageStream.vue'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const { t } = useI18n()
const tool = ref(props.product.thing_model.services[0]?.id ?? '')
const args = ref('{}')
const output = ref('')
const problem = ref('')

async function call() {
  problem.value = ''
  output.value = ''
  let parsed: Record<string, unknown>
  try {
    parsed = JSON.parse(args.value || '{}')
  } catch {
    problem.value = t('control.badJson')
    return
  }
  await act(async () => {
    const command = await api.devices.invoke(props.device.id, tool.value, parsed)
    output.value = JSON.stringify({ target: command.service, outcome: command.outcome, created_at: command.created_at }, null, 2)
  })
}
</script>

<template>
  <div class="layout">
    <MessageStream :key="device.id" :device-id="device.id" :device-key="device.device_key" />

    <section v-if="product.thing_model.services.length" class="card">
      <div class="card-head"><h2>{{ t('debug.call') }}</h2></div>
      <el-form label-position="top" @submit.prevent="call">
        <el-form-item :label="t('debug.tool')">
          <el-select v-model="tool">
            <el-option v-for="s in product.thing_model.services" :key="s.id" :value="s.id" :label="s.name" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('control.arguments')" :error="problem">
          <el-input v-model="args" type="textarea" :rows="4" class="mono" />
        </el-form-item>
        <el-button type="primary" native-type="submit" :disabled="device.status !== 'active'">{{ t('control.invoke') }}</el-button>
      </el-form>
      <pre v-if="output" class="mono">{{ output }}</pre>
    </section>
  </div>
</template>

<style scoped>
.layout {
  display: flex;
  flex-direction: column;
  gap: var(--s-m);
  min-width: 0;
}
pre {
  padding: var(--s-m);
  overflow: auto;
  border-radius: var(--r-banner);
  background: var(--c-round-off);
  color: var(--c-ink);
}
</style>
