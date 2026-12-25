<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { DeviceEvent } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import { act } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const { t } = useI18n()
const fmt = useFormat()

const events = useAsync(() => api.devices.events(props.device.id))
const extra = ref<DeviceEvent[]>([])
const live = ref(props.device.online)
const type = ref('')
let sequence = 0
let timer: ReturnType<typeof setInterval> | undefined

// Stands in for the live stream the real API will push.
watch(live, (on) => {
  clearInterval(timer)
  if (!on) return
  timer = setInterval(() => {
    const sample = events.data.value?.[sequence % (events.data.value.length || 1)]
    if (sample) extra.value = [{ ...sample, id: `live-${sequence}`, time: new Date().toISOString() }, ...extra.value].slice(0, 100)
    sequence++
  }, 2500)
}, { immediate: true })
onBeforeUnmount(() => clearInterval(timer))

const stream = computed(() => [...extra.value, ...(events.data.value ?? [])].filter((e) => !type.value || e.type === type.value))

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
  <div class="grid layout" :class="{ tools: product.thing_model.services.length }">
    <section class="card">
      <div class="card-head row">
        <h2>{{ t('debug.stream') }}</h2>
        <div class="row">
          <el-select v-model="type" :empty-values="[null, undefined]" class="type" :aria-label="t('debug.type')">
            <el-option value="" :label="t('debug.allTypes')" />
            <el-option v-for="k in ['online', 'property', 'message', 'command']" :key="k" :value="k" :label="t(`eventType.${k}`)" />
          </el-select>
          <el-switch v-model="live" :active-text="t('debug.live')" />
        </div>
      </div>
      <AsyncState :loading="events.loading.value" :error="events.error.value" :empty="!stream.length" :empty-text="t('debug.none')" @retry="events.reload">
        <ul class="stream" aria-live="off">
          <li v-for="e in stream" :key="e.id">
            <span class="tiny muted num">{{ fmt.time(e.time) }}</span>
            <el-tag size="small" type="info" disable-transitions>{{ t(`eventType.${e.type}`) }}</el-tag>
            <code class="mono wrap-any">{{ e.detail }}</code>
          </li>
        </ul>
      </AsyncState>
    </section>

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
.layout.tools {
  grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
  align-items: start;
}
.type {
  width: 140px;
}
.stream {
  max-height: 460px;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}
.stream li {
  display: grid;
  grid-template-columns: 90px 72px minmax(0, 1fr);
  gap: var(--s-s);
  align-items: center;
  padding: 6px 0;
  border-bottom: 1px solid var(--c-hairline);
}
pre {
  padding: var(--s-m);
  overflow: auto;
  border-radius: var(--r-banner);
  background: var(--c-round-off);
  color: var(--c-ink);
}
</style>
