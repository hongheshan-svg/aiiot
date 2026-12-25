<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const { t } = useI18n()
const fmt = useFormat()

const chosen = ref('')
const sessions = useAsync(() => api.devices.sessions(props.device.id))
const current = computed(() => chosen.value || sessions.data.value?.[0]?.id || '')
const messages = useAsync(() => (current.value ? api.devices.messages(current.value) : Promise.resolve([])), [current])
</script>

<template>
  <AsyncState :loading="sessions.loading.value" :error="sessions.error.value" :empty="!sessions.data.value?.length" :empty-text="t('chat.none')" class="card" @retry="sessions.reload">
    <div class="layout">
      <ul class="card sessions">
        <li v-for="s in sessions.data.value" :key="s.id">
          <button type="button" :class="{ on: s.id === current }" @click="chosen = s.id">
            <span class="row">
              <strong>{{ fmt.dateTime(s.started_at) }}</strong>
              <span class="spacer" />
              <span class="tiny muted">{{ t('chat.turns', { n: s.turn_count }, s.turn_count) }}</span>
            </span>
            <span class="small muted">{{ s.summary }}</span>
            <span class="tiny muted">{{ s.agent_name }}</span>
          </button>
        </li>
      </ul>
      <section class="card">
        <AsyncState :loading="messages.loading.value" :error="messages.error.value" :empty="!messages.data.value?.length" @retry="messages.reload">
          <div class="thread">
            <div v-for="m in messages.data.value" :key="m.id" class="msg" :class="m.role">
              <div class="bubble">
                <span v-if="m.role === 'tool'" class="tiny mono">{{ m.tool_name }} · </span>{{ m.text }}
              </div>
              <span class="tiny muted">{{ t(`chat.role.${m.role}`) }} · {{ fmt.time(m.created_at) }}</span>
            </div>
          </div>
        </AsyncState>
      </section>
    </div>
  </AsyncState>
</template>

<style scoped>
.layout {
  display: grid;
  grid-template-columns: 300px minmax(0, 1fr);
  gap: var(--s-l);
  align-items: start;
}
.sessions {
  margin: 0;
  padding: var(--s-xs);
  list-style: none;
}
.sessions button {
  display: flex;
  flex-direction: column;
  gap: 2px;
  width: 100%;
  padding: var(--s-s) var(--s-m);
  border: 0;
  border-radius: var(--r-banner);
  background: transparent;
  color: var(--c-ink);
  text-align: left;
  cursor: pointer;
}
.sessions button.on {
  background: var(--c-primary-tint);
}
.thread {
  display: flex;
  flex-direction: column;
  gap: var(--s-m);
  max-width: 720px;
  margin: 0 auto;
}
.msg {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
}
.msg.user {
  align-items: flex-end;
}
.msg.tool {
  align-items: center;
}
.bubble {
  max-width: 80%;
  padding: var(--s-s) var(--s-ml);
  border-radius: 18px;
  background: var(--c-round-off);
  color: var(--c-ink);
  overflow-wrap: anywhere;
}
.user .bubble {
  background: var(--c-primary);
  color: var(--c-on-primary);
}
.tool .bubble {
  border: 1px dashed var(--c-hairline);
  background: transparent;
  color: var(--c-secondary);
}
</style>
