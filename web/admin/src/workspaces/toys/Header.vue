<script setup lang="ts">
// A toy's page starts with who it is speaking as, and what a parent would do.
import { ElMessage } from 'element-plus'
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Agent } from '@/api/types'
import BatteryMark from '@/components/BatteryMark.vue'
import CharacterAvatar from '@/components/CharacterAvatar.vue'
import { act, confirmDanger } from '@/lib/actions'
import type { HeaderProps } from '../types'
import TalkState from './TalkState.vue'

const props = defineProps<HeaderProps>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()

const character = computed(() => props.summary?.character)
const battery = computed(() => props.summary?.values.battery?.value)
const volumeSpec = computed(() => props.product.thing_model.properties.find((p) => p.id === 'volume' && p.access === 'rw'))
const volume = ref(0)
watch(() => props.summary?.values.volume?.value, (v) => (volume.value = typeof v === 'number' ? v : 0), { immediate: true })
const disabled = computed(() => props.preview || props.device.status !== 'active')
const has = (capability: 'ota' | 'mcp') => props.product.capabilities.includes(capability)

const picking = ref(false)
const agents = ref<Agent[]>([])

async function setVolume(value: number | number[]) {
  let queued = false
  const ok = await act(async () => {
    queued = (await api.devices.setProperty(props.device.id, 'volume', String(value))).state === 'queued'
  })
  if (ok) ElMessage.success(t(queued ? 'ws.toys.header.volumeQueued' : 'ws.toys.header.volumeSent'))
}

async function openPicker() {
  if (await act(async () => (agents.value = await api.agents.list()))) picking.value = true
}

async function choose(id: string) {
  if (await act(() => api.devices.update(props.device.id, { agent_id: id }), t('ws.toys.header.changed'))) {
    picking.value = false
    emit('changed')
  }
}

async function restart() {
  if (!(await confirmDanger(t('ws.toys.header.confirmRestart', { device: props.device.name }), t('ws.toys.header.restart')))) return
  let queued = false
  if (await act(async () => (queued = (await api.devices.invoke(props.device.id, 'reboot', '')).state === 'queued'))) {
    ElMessage.success(t(queued ? 'control.queued' : 'control.done'))
    emit('changed')
  }
}

async function upgrade() {
  if (!(await confirmDanger(t('devices.confirm.upgrade', { n: 1 }, 1), t('ws.toys.header.upgrade')))) return
  if (await act(() => api.devices.upgrade([props.device.id]), t('upgrade.requested'))) emit('changed')
}
</script>

<template>
  <section class="card toy">
    <div class="persona">
      <CharacterAvatar :name="character?.name ?? '?'" :hue="character?.hue ?? 220" :size="84" />
      <div>
        <span class="small muted">{{ t('ws.toys.header.speakingAs') }}</span>
        <h2>{{ character?.name ?? t('ws.toys.header.noCharacter') }}</h2>
        <TalkState :talking="summary?.talking" :online="device.online" />
      </div>
    </div>

    <dl class="numbers">
      <div>
        <dt>{{ t('ws.toys.header.battery') }}</dt>
        <dd><BatteryMark :value="battery" /></dd>
      </div>
      <div>
        <dt>{{ t('ws.toys.header.today') }}</dt>
        <dd class="num">{{ t('ws.toys.header.turns', { n: summary?.conversations_today ?? 0 }) }}</dd>
      </div>
    </dl>

    <div class="controls">
      <label v-if="volumeSpec" class="volume">
        <span class="small muted">{{ t('ws.toys.header.volume') }} <b class="num">{{ volume }}%</b></span>
        <el-slider v-model="volume" :min="volumeSpec.min ?? 0" :max="volumeSpec.max ?? 100" :disabled="disabled" :aria-label="t('ws.toys.header.volume')" @change="setVolume" />
      </label>
      <div class="row">
        <el-button type="primary" :disabled="disabled" @click="openPicker">{{ t('ws.toys.header.change') }}</el-button>
        <el-button v-if="has('mcp')" :disabled="disabled" @click="restart">{{ t('ws.toys.header.restart') }}</el-button>
        <el-button v-if="has('ota')" :disabled="disabled" @click="upgrade">{{ t('ws.toys.header.upgrade') }}</el-button>
      </div>
    </div>

    <el-dialog v-model="picking" :title="t('ws.toys.header.pick')" width="460">
      <button v-for="a in agents" :key="a.id" type="button" class="choice" :class="{ on: a.id === character?.id }" @click="choose(a.id)">
        <CharacterAvatar :name="a.name" :hue="a.id === character?.id ? character.hue : 220" :url="a.avatar_url" />
        <span><strong>{{ a.name }}</strong><span class="small muted">{{ a.description }}</span></span>
      </button>
    </el-dialog>
  </section>
</template>

<style scoped>
.toy {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: var(--s-l) 40px;
  background-image: linear-gradient(100deg, var(--c-primary-tint), transparent 46%);
}
.persona {
  display: flex;
  align-items: center;
  gap: var(--s-l);
  min-width: 220px;
}
h2 {
  font-size: 22px;
  line-height: 30px;
}
.numbers {
  display: flex;
  gap: var(--s-xxl);
  margin: 0;
}
dt {
  font-size: 13px;
  color: var(--c-secondary);
}
dd {
  margin: var(--s-xxs) 0 0;
  font-size: 18px;
  font-weight: 700;
  color: var(--c-ink);
}
.controls {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: var(--s-s);
  min-width: 300px;
}
.volume {
  display: block;
  padding: 0 var(--s-xs);
}
.choice {
  display: flex;
  align-items: center;
  gap: var(--s-m);
  width: 100%;
  margin-bottom: var(--s-xs);
  padding: var(--s-s) var(--s-ml);
  border: 1.5px solid var(--c-hairline);
  border-radius: var(--r-banner);
  background: transparent;
  color: var(--c-ink);
  text-align: left;
  cursor: pointer;
}
.choice.on {
  border-color: var(--c-primary);
  background: var(--c-primary-tint);
}
.choice > span:last-child {
  display: flex;
  flex-direction: column;
}
</style>
