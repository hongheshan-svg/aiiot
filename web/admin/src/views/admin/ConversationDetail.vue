<script setup lang="ts">
// One conversation. Every read of its messages is recorded, so nothing here
// reads them again by itself.
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api } from '@/api'
import type { Transcript } from '@/api/admin'
import AsyncState from '@/components/AsyncState.vue'
import PageHeader from '@/components/PageHeader.vue'
import TalkGrant from '@/components/TalkGrant.vue'
import { act } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import '@/i18n/admin'

const { t } = useI18n()
const fmt = useFormat()
const session = useSession()
const id = String(useRoute().params.id)
const messages = ref<Transcript[]>([])
const cursor = ref('')

const { data, loading, error, reload } = useAsync(async () => {
  if (!session.can('conversation.read')) return null
  const conversation = await api.admin.conversation(id)
  const first = await api.admin.messages(id, { limit: 100 })
  messages.value = first.items
  cursor.value = first.next_cursor
  return conversation
})

async function more() {
  await act(async () => {
    const next = await api.admin.messages(id, { limit: 100, cursor: cursor.value })
    messages.value.push(...next.items)
    cursor.value = next.next_cursor
  })
}
</script>

<template>
  <PageHeader :title="t('adm.talk.messages')" :subtitle="data ? [data.device_name || data.device_key, data.agent_name, fmt.dateTime(data.started_at)].filter(Boolean).join(' · ') : ''">
    <template #crumbs><router-link to="/platform/conversations" class="small">{{ t('adm.talk.back') }}</router-link></template>
  </PageHeader>
  <TalkGrant v-if="!session.can('conversation.read')" />
  <div v-else class="stack">
    <el-alert type="warning" :title="t('adm.talk.recorded')" :description="t('adm.talk.only')" :closable="false" show-icon />
    <section class="card">
      <AsyncState :loading="loading" :error="error" :empty="!messages.length" :empty-text="t('adm.talk.noMessages')" @retry="reload">
        <div class="thread">
          <div v-for="m in messages" :key="m.id" class="msg" :class="m.role">
            <!-- Interpolation only: what was said is text, never markup. -->
            <div class="bubble">
              <span v-if="m.role === 'tool'" class="tiny mono">{{ m.tool_name }} · </span>{{ m.role === 'tool' && !m.text ? t('adm.talk.toolResult') : m.text }}
            </div>
            <span class="tiny muted">{{ t(`adm.talk.role.${m.role}`) }} · {{ fmt.time(m.created_at) }}</span>
          </div>
          <div v-if="cursor" class="row"><span class="spacer" /><el-button @click="more">{{ t('common.loadMore') }}</el-button><span class="spacer" /></div>
        </div>
      </AsyncState>
    </section>
  </div>
</template>

<style scoped>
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
  white-space: pre-wrap;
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
