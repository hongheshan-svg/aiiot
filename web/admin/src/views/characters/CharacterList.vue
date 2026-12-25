<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Agent } from '@/api/types'
import AppIcon from '@/components/AppIcon.vue'
import AsyncState from '@/components/AsyncState.vue'
import NotAvailable from '@/components/NotAvailable.vue'
import PageHeader from '@/components/PageHeader.vue'
import { act, confirmDanger } from '@/lib/actions'
import { useAsync } from '@/lib/useAsync'
import CharacterForm from './CharacterForm.vue'

defineOptions({ inheritAttrs: false })
const { t } = useI18n()
const { data, loading, error, reload } = useAsync(async () => {
  if (!api.features.agents) return { agents: [], voices: [], llms: [], products: [] }
  const [agents, voices, llms, products] = await Promise.all([
    api.agents.list(),
    api.agents.voices(),
    api.agents.llmProfiles(),
    api.products.list(),
  ])
  return { agents, voices, llms, products: products.filter((p) => p.capabilities.includes('voice')) }
})

/** The character being edited, `null` for a new one, `undefined` when closed. */
const editing = ref<Agent | null>()
const voiceName = (id: string) => data.value?.voices.find((v) => v.id === id)?.name ?? '—'
const canCreate = computed(() => !!data.value?.voices.length)

async function setDefault(agent: Agent, productId: string) {
  if (await act(() => api.products.update(productId, { default_agent_id: agent.id }), t('common.saved'))) await reload()
}

async function remove(agent: Agent) {
  const message = agent.default_for.length
    ? t('character.confirmDeleteUsed', { name: agent.name, products: agent.default_for.join(', ') })
    : t('character.confirmDelete', { name: agent.name })
  if (!(await confirmDanger(message, t('common.delete')))) return
  if (await act(() => api.agents.remove(agent.id), t('character.deleted'))) await reload()
}
</script>

<template>
  <PageHeader :title="t('nav.characters')" :subtitle="t('character.subtitle')">
    <el-button v-if="api.features.agents" type="primary" :disabled="!canCreate" @click="editing = null">
      <AppIcon name="plus" :size="14" class="lead" />{{ t('character.new') }}
    </el-button>
  </PageHeader>

  <NotAvailable v-if="!api.features.agents" />
  <AsyncState v-else :loading="loading && !data" :error="error" :empty="!data?.agents.length" :empty-text="t('character.none')" :rows="8" class="card" @retry="reload">
    <div class="cards">
      <article v-for="agent in data?.agents" :key="agent.id" class="card agent">
        <header>
          <span class="avatar">
            <img v-if="agent.avatar_url" :src="agent.avatar_url" alt="" />
            <template v-else>{{ agent.name.slice(0, 1) }}</template>
          </span>
          <div class="title">
            <h2 class="ellipsis">{{ agent.name }}</h2>
            <span class="small muted">{{ agent.language ? t(`language.${agent.language}`) : t('character.followDevice') }} · {{ voiceName(agent.voice_id) }}</span>
          </div>
        </header>
        <p class="description">{{ agent.description }}</p>
        <p class="greeting">“{{ agent.greeting }}”</p>
        <div class="row defaults">
          <el-tag v-for="name in agent.default_for" :key="name" disable-transitions class="default-tag">
            {{ t('character.defaultFor', { name }) }}
          </el-tag>
        </div>
        <footer class="row">
          <el-button @click="editing = agent">{{ t('common.edit') }}</el-button>
          <el-dropdown trigger="click" @command="(id: string) => setDefault(agent, id)">
            <el-button text round>{{ t('character.setDefault') }}</el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item v-for="p in data?.products" :key="p.id" :command="p.id" :disabled="p.default_agent_id === agent.id">{{ p.name }}</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
          <span class="spacer" />
          <el-button text circle :aria-label="t('common.delete')" :title="t('common.delete')" @click="remove(agent)"><AppIcon name="trash" :size="16" /></el-button>
        </footer>
      </article>
    </div>
  </AsyncState>

  <CharacterForm
    v-if="editing !== undefined && data"
    :agent="editing"
    :voices="data.voices"
    :llms="data.llms"
    @close="editing = undefined"
    @saved="reload"
  />
</template>

<style scoped>
.lead {
  margin-right: 6px;
}
.cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
  gap: var(--s-l);
}
.agent {
  display: flex;
  flex-direction: column;
  gap: var(--s-s);
}
header {
  display: flex;
  align-items: center;
  gap: var(--s-m);
}
.title {
  min-width: 0;
}
.avatar {
  display: inline-flex;
  flex: none;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  overflow: hidden;
  border-radius: 50%;
  color: #fff;
  background: var(--tone-purple);
  font-size: 20px;
  font-weight: 600;
}
.avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
p {
  margin: 0;
}
.greeting {
  padding: var(--s-xs) var(--s-ml);
  border-radius: 18px;
  background: var(--c-round-off);
  color: var(--c-ink);
}
.default-tag {
  max-width: 100%;
  height: auto;
  white-space: normal;
}
footer {
  margin-top: auto;
  padding-top: var(--s-xs);
}
</style>
