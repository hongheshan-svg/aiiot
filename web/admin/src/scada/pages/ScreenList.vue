<script setup lang="ts">
import { computed, reactive, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import PageHeader from '@/components/PageHeader.vue'
import { act, confirmDanger } from '@/lib/actions'
import { formatDateTime } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import type { Line } from '@/workspaces/types'
import type { Permission, Screen, ScreenKind } from '../model/types'
import PanZoom from '../runtime/PanZoom.vue'
import ScreenView from '../runtime/ScreenView.vue'
import MockLogic from './MockLogic.vue'
import MockReports from './MockReports.vue'
import ShareDialog from './ShareDialog.vue'

const props = defineProps<{ line: Line }>()
const { t, locale } = useI18n()
const router = useRouter()

const tab = ref('screens')
const permission = ref<Permission>('operate')
const { data, loading, error, reload } = useAsync(async () => {
  const [screens, context, conditions] = await Promise.all([
    api.scada.list(props.line.categories),
    api.scada.context(props.line.categories),
    api.scada.conditions(),
  ])
  permission.value = conditions.permission
  return { screens, context }
})
const canEdit = computed(() => permission.value !== 'view')
const sharing = shallowRef<Screen | null>(null)

const path = (screen: Screen, page: 'edit' | 'run') => `/screens/${props.line.id}/${screen.id}/${page}`
const run = (screen: Screen, version?: number | 'draft') => router.push({ path: path(screen, 'run'), query: version ? { version } : {} })

const creating = reactive({ open: false, name: '', kind: 'mimic' as ScreenKind })
async function create(): Promise<void> {
  await act(async () => {
    const screen = await api.scada.create(props.line.categories, creating.kind, creating.name.trim() || t('scada.list.untitled'))
    creating.open = false
    await router.push(path(screen, 'edit'))
  })
}
async function duplicate(screen: Screen): Promise<void> {
  if (await act(() => api.scada.duplicate(screen.id, t('scada.list.copyOf', { name: screen.name })))) await reload()
}
async function remove(screen: Screen): Promise<void> {
  if (!(await confirmDanger(t('scada.list.removeConfirm', { name: screen.name }), t('scada.list.remove')))) return
  if (await act(() => api.scada.remove(screen.id))) await reload()
}
async function reset(): Promise<void> {
  if (!(await confirmDanger(t('scada.resetConfirm'), t('scada.reset')))) return
  if (await act(() => api.scada.reset())) await reload()
}
async function setPermission(value: Permission): Promise<void> {
  permission.value = (await api.scada.setConditions({ permission: value })).permission
}
</script>

<template>
  <PageHeader :title="t('scada.title')" :subtitle="t('scada.subtitle')">
    <span class="muted small">{{ t('scada.list.permission') }}</span>
    <el-radio-group :model-value="permission" size="small" @change="(v) => setPermission(v as Permission)">
      <el-radio-button v-for="p in ['view', 'edit', 'operate']" :key="p" :value="p">{{ t(`scada.permission.${p}`) }}</el-radio-button>
    </el-radio-group>
    <el-button @click="reset">{{ t('scada.reset') }}</el-button>
    <el-button type="primary" :disabled="!canEdit" @click="Object.assign(creating, { open: true, name: '', kind: 'mimic' })">{{ t('scada.list.create') }}</el-button>
  </PageHeader>
  <p class="muted small">{{ t('scada.prototype') }}<template v-if="!canEdit"> · {{ t('scada.list.viewOnly') }}</template></p>
  <el-tabs v-model="tab">
    <el-tab-pane name="screens" :label="t('scada.tabs.screens')">
      <AsyncState :loading="loading && !data" :error="error" :empty="!data?.screens.length" :empty-text="t('scada.list.none')" @retry="reload">
        <div class="cards">
          <article v-for="screen in data!.screens" :key="screen.id" class="card" :data-screen="screen.id">
            <button type="button" class="thumb" :aria-label="`${t('scada.list.open')} ${screen.name}`" @click="run(screen)">
              <PanZoom :width="screen.draft.width" :height="screen.draft.height" fixed>
                <ScreenView :document="screen.versions.at(-1)?.document ?? screen.draft" still />
              </PanZoom>
            </button>
            <h2 class="ellipsis" :title="screen.name">{{ screen.name }}</h2>
            <div class="row">
              <el-tag type="info" disable-transitions>{{ t(`scada.kind.${screen.draft.kind}`) }}</el-tag>
              <el-tag v-if="screen.versions.length" type="success" disable-transitions>{{ t('scada.list.published', { n: screen.versions.at(-1)!.number }) }}</el-tag>
              <el-tag v-else type="info" disable-transitions>{{ t('scada.list.unpublished') }}</el-tag>
              <el-tag v-if="screen.dirty && screen.versions.length" type="warning" disable-transitions>{{ t('scada.list.draft') }}</el-tag>
            </div>
            <ul class="versions">
              <li v-for="v in [...screen.versions].reverse().slice(0, 3)" :key="v.number" class="small">
                <span>{{ t('scada.list.version', { n: v.number }) }}</span>
                <span class="muted ellipsis" :title="t('scada.list.frozen')">{{ t('scada.list.at', { time: formatDateTime(v.publishedAt, locale) }) }}</span>
                <el-button link type="primary" size="small" @click="run(screen, v.number)">{{ t('scada.list.open') }}</el-button>
              </li>
            </ul>
            <div class="row actions">
              <el-button size="small" type="primary" :disabled="!screen.versions.length" @click="run(screen)">{{ t('scada.list.run') }}</el-button>
              <el-button size="small" :disabled="!canEdit" @click="router.push(path(screen, 'edit'))">{{ t('scada.list.edit') }}</el-button>
              <el-button v-if="screen.dirty" size="small" @click="run(screen, 'draft')">{{ t('scada.list.preview') }}</el-button>
              <span class="spacer" />
              <el-button size="small" link :disabled="!canEdit" @click="duplicate(screen)">{{ t('scada.list.duplicate') }}</el-button>
              <el-button size="small" link :disabled="!canEdit || !screen.versions.length" :title="screen.versions.length ? undefined : t('scada.list.noShare')" @click="sharing = screen">{{ t('scada.list.share') }}</el-button>
              <el-button size="small" link type="danger" :disabled="!canEdit" @click="remove(screen)">{{ t('scada.list.remove') }}</el-button>
            </div>
          </article>
        </div>
      </AsyncState>
    </el-tab-pane>
    <el-tab-pane name="logic" :label="t('scada.tabs.logic')" lazy><MockLogic /></el-tab-pane>
    <el-tab-pane name="reports" :label="t('scada.tabs.reports')" lazy><MockReports /></el-tab-pane>
  </el-tabs>

  <el-dialog v-model="creating.open" :title="t('scada.list.createTitle')" width="min(420px, 94%)">
    <el-form label-position="top" @submit.prevent="create">
      <el-form-item :label="t('scada.list.name')"><el-input v-model="creating.name" maxlength="60" :placeholder="t('scada.list.untitled')" /></el-form-item>
      <el-form-item :label="t('scada.list.type')">
        <el-radio-group v-model="creating.kind">
          <el-radio-button value="mimic">{{ t('scada.kind.mimic') }}</el-radio-button>
          <el-radio-button value="wall">{{ t('scada.kind.wall') }} 1920×1080</el-radio-button>
        </el-radio-group>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="creating.open = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" @click="create">{{ t('scada.list.create') }}</el-button>
    </template>
  </el-dialog>
  <ShareDialog v-if="sharing && data" :screen="sharing" :sites="data.context.sites" @close="sharing = null" />
</template>

<style scoped>
p {
  margin: 0 0 var(--s-s);
}
.cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(360px, 1fr));
  gap: var(--s-l);
}
.card {
  display: flex;
  flex-direction: column;
  gap: var(--s-s);
}
.thumb {
  display: block;
  height: 200px;
  padding: 0;
  overflow: hidden;
  border: 1px solid var(--c-hairline);
  border-radius: var(--r-banner);
  background: transparent;
  cursor: pointer;
}
.thumb :deep(.pan-zoom) {
  pointer-events: none;
}
.versions {
  min-height: 24px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.versions li {
  display: grid;
  grid-template-columns: 32px minmax(0, 1fr) max-content;
  align-items: center;
  gap: var(--s-xs);
}
.actions .el-button + .el-button {
  margin-left: 0;
}
</style>
