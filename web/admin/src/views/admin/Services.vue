<script setup lang="ts">
// Every outside service the platform calls: what is set up, whether it works,
// and what is still missing.
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Credential, ServiceKind, ServiceState } from '@/api/admin'
import AsyncState from '@/components/AsyncState.vue'
import Denied from '@/components/Denied.vue'
import PageHeader from '@/components/PageHeader.vue'
import { act, confirmDanger } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { localized } from '@/lib/serviceForm'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import SetupDialog from './services/SetupDialog.vue'
import TestPanel from './services/TestPanel.vue'
import TryPanel from './services/TryPanel.vue'
import VoiceSlots from './services/VoiceSlots.vue'
import '@/i18n/admin'

const { t, locale } = useI18n()
const fmt = useFormat()
const session = useSession()

const scope = ref<'tenant' | 'platform'>('tenant')
const platform = computed(() => scope.value === 'platform')
const mayPlatform = computed(() => session.can('platform_service.manage'))
const mayManage = computed(() => platform.value || session.can('credential.manage'))

async function all(forPlatform: boolean): Promise<Credential[]> {
  const out: Credential[] = []
  let cursor: string | undefined
  do {
    const page = await api.admin.credentials({ cursor, limit: 100 }, forPlatform)
    out.push(...page.items)
    cursor = page.next_cursor || undefined
  } while (cursor)
  return out
}

const { data, loading, error, reload } = useAsync(async () => {
  if (!session.can('credential.read')) return null
  const forPlatform = platform.value
  const [catalog, overview, rows, system] = await Promise.all([
    api.admin.serviceCatalog(), api.admin.serviceOverview(forPlatform), all(forPlatform),
    forPlatform ? api.admin.systemStatus() : Promise.resolve(null),
  ])
  return { catalog, overview, rows, system }
})
watch(scope, reload)

// A reload after a test or a change keeps the page in place.
const shown = ref(data.value)
watch(data, (value) => (shown.value = value ?? shown.value))
watch(scope, () => (shown.value = null))

const cards = computed(() =>
  (shown.value?.overview.kinds ?? []).map((state) => ({
    state,
    providers: shown.value?.catalog.kinds.find((k) => k.kind === state.kind)?.providers ?? [],
    rows: shown.value?.rows.filter((r) => r.kind === state.kind) ?? [],
  })),
)
const providerTitle = (kind: ServiceKind, name: string) =>
  localized(shown.value?.catalog.kinds.find((k) => k.kind === kind)?.providers.find((p) => p.name === name)?.title, locale.value) || name
const testable = (row: Credential) =>
  !!shown.value?.catalog.kinds.find((k) => k.kind === row.kind)?.providers.find((p) => p.name === row.provider)?.testable

const missing = computed(() => shown.value?.overview.features.filter((f) => !f.ready) ?? [])
const ready = computed(() => shown.value?.overview.features.filter((f) => f.ready) ?? [])
const missingText = (kinds: string[]) => kinds.map((k) => t(`adm.svc.missing.${k}`)).join(t('adm.svc.and'))

const tones = { ok: 'success', failing: 'danger', untested: 'warning', disabled: 'info', not_configured: 'info' } as const
const since = (s: ServiceState) =>
  s.state === 'ok' && s.ok_since ? t('adm.svc.workingSince', { time: fmt.dateTime(s.ok_since) })
    : s.state === 'failing' ? [s.reason && t(`adm.svc.reasons.${s.reason}`), s.tested_at && fmt.dateTime(s.tested_at)].filter(Boolean).join(' · ')
      : ''

const setup = ref<{ kind: ServiceKind; credential: Credential | null } | null>(null)
const setupOpen = ref(false)
function edit(kind: ServiceKind, credential: Credential | null) {
  setup.value = { kind, credential }
  setupOpen.value = true
}
const testing = ref<Credential | null>(null)
const testOpen = ref(false)
function test(row: Credential) {
  testing.value = row
  testOpen.value = true
}
async function remove(row: Credential) {
  let message = t(platform.value ? 'adm.svc.confirmDeletePlatform' : 'adm.svc.confirmDelete', { name: row.name })
  // Voices cloned into its speaker slots go with it.
  if (row.kind === 'tts') {
    const slots = await api.admin.voiceSlots(row.id, platform.value).catch(() => null)
    if (slots?.total) message += ' ' + t('adm.svc.slots.confirmDelete')
  }
  if (!(await confirmDanger(message, t('common.delete')))) return
  if (await act(() => api.admin.removeCredential(row.id, platform.value), t('adm.svc.deleted'))) await reload()
}
</script>

<template>
  <PageHeader :title="t('nav.services')" :subtitle="t(platform ? 'adm.svc.subtitlePlatform' : 'adm.svc.subtitle')">
    <el-radio-group v-if="mayPlatform" v-model="scope" :aria-label="t('adm.svc.scope')">
      <el-radio-button value="tenant">{{ t('adm.svc.scopeTenant') }}</el-radio-button>
      <el-radio-button value="platform">{{ t('adm.svc.scopePlatform') }}</el-radio-button>
    </el-radio-group>
  </PageHeader>
  <Denied v-if="!session.can('credential.read')" />
  <AsyncState v-else :loading="loading && !shown" :error="error" @retry="reload">
    <div v-if="shown" class="stack">
      <section class="card">
        <div class="card-head"><h2>{{ t(platform ? 'adm.svc.coverage' : 'adm.svc.overview') }}</h2></div>
        <ul class="features">
          <li v-for="f in missing" :key="f.feature">
            <el-tag type="warning" disable-transitions>{{ t('adm.svc.notReady') }}</el-tag>
            <span>{{ t(`adm.svc.features.${f.feature}`, { missing: missingText(f.missing) }) }}</span>
          </li>
          <li v-for="f in ready" :key="f.feature">
            <el-tag type="success" disable-transitions>{{ t('adm.svc.ready') }}</el-tag>
            <span>{{ t(`adm.svc.featureNames.${f.feature}`) }}</span>
          </li>
        </ul>
        <p v-if="!platform" class="small muted">{{ t(shown.overview.platform_allowed ? 'adm.svc.platformAllowed' : 'adm.svc.platformNotAllowed') }}</p>
      </section>

      <div class="kinds">
        <section v-for="c in cards" :key="c.state.kind" class="card kind" :data-kind="c.state.kind">
          <div class="card-head">
            <h2>{{ t(`adm.svc.kinds.${c.state.kind}`) }}</h2>
            <el-tag :type="tones[c.state.state]" disable-transitions>{{ t(`adm.svc.states.${c.state.state}`) }}</el-tag>
          </div>
          <p class="small muted">{{ t(`adm.svc.purposes.${c.state.kind}`) }}</p>
          <p v-if="c.state.source !== 'none'" class="small">
            {{ t('adm.svc.providedBy') }}: <strong>{{ t(`adm.svc.sources.${c.state.source}`) }}</strong>
            <template v-if="c.state.provider"> · {{ providerTitle(c.state.kind, c.state.provider) }}</template>
          </p>
          <p v-if="since(c.state)" class="small" :class="{ problem: c.state.state === 'failing' }">{{ since(c.state) }}</p>
          <p v-if="c.state.source === 'platform' && !platform" class="small muted">{{ t('adm.svc.platformHidden') }}</p>
          <p v-if="c.state.kind === 'vision' && !c.rows.length && c.state.source !== 'none'" class="small muted">{{ t('adm.svc.visionFallback') }}</p>

          <ul v-if="c.rows.length" class="rows">
            <li v-for="row in c.rows" :key="row.id">
              <div class="what">
                <strong>{{ row.name }}</strong>
                <span class="small muted">{{ providerTitle(c.state.kind, row.provider) }}{{ row.languages.length ? ` · ${row.languages.join(', ')}` : '' }}</span>
                <span class="row wrap">
                  <el-tag v-if="row.is_default" size="small" disable-transitions>{{ t('adm.svc.isDefault') }}</el-tag>
                  <el-tag v-if="!row.enabled" size="small" type="info" disable-transitions>{{ t('adm.svc.states.disabled') }}</el-tag>
                  <el-tag v-else size="small" :type="tones[row.status.state]" disable-transitions>{{ t(`adm.svc.states.${row.status.state}`) }}</el-tag>
                  <span v-if="row.status.state === 'failing' && row.status.reason" class="tiny problem">{{ t(`adm.svc.reasons.${row.status.reason}`) }}</span>
                  <span v-else-if="row.status.tested_at" class="tiny muted">{{ t('adm.svc.testedAt', { time: fmt.dateTime(row.status.tested_at) }) }}</span>
                </span>
                <VoiceSlots v-if="row.kind === 'tts'" :key="`${row.id} ${row.updated_at}`" :credential="row" :platform="platform" :editable="mayManage" />
              </div>
              <div v-if="mayManage" class="row wrap actions">
                <el-button v-if="testable(row)" size="small" @click="test(row)">{{ t('adm.svc.test') }}</el-button>
                <el-button size="small" @click="edit(c.state.kind, row)">{{ t('common.edit') }}</el-button>
                <el-button size="small" type="danger" plain @click="remove(row)">{{ t('common.delete') }}</el-button>
              </div>
            </li>
          </ul>

          <p v-if="!c.providers.length" class="small muted">{{ t('adm.svc.noProvider') }}</p>
          <div v-else-if="mayManage"><el-button size="small" type="primary" plain @click="edit(c.state.kind, null)">{{ t('adm.svc.add') }}</el-button></div>
        </section>
      </div>

      <TryPanel v-if="!platform && mayManage" :key="session.tenantId" :title="providerTitle" />

      <section v-if="platform && shown.system" class="card">
        <div class="card-head"><h2>{{ t('adm.svc.system.title') }}</h2></div>
        <p class="small muted">{{ t('adm.svc.system.note') }}</p>
        <el-table :data="shown.system.components">
          <el-table-column :label="t('adm.svc.system.component')" min-width="160">
            <template #default="{ row }">{{ t(`adm.svc.system.components.${row.component}`) }}</template>
          </el-table-column>
          <el-table-column :label="t('adm.svc.system.driver')" min-width="140" prop="driver" />
          <el-table-column :label="t('adm.status')" width="140">
            <template #default="{ row }">
              <el-tag :type="row.healthy ? 'success' : 'danger'" disable-transitions>{{ t(row.healthy ? 'adm.svc.system.healthy' : 'adm.svc.system.unhealthy') }}</el-tag>
            </template>
          </el-table-column>
        </el-table>
      </section>
    </div>
  </AsyncState>

  <SetupDialog
    v-if="setup" v-model="setupOpen" :kind="setup.kind" :credential="setup.credential" :platform="platform"
    :providers="shown?.catalog.kinds.find((k) => k.kind === setup?.kind)?.providers ?? []" @saved="reload" @tested="reload"
  />
  <el-dialog v-model="testOpen" :title="t('adm.svc.testTitle', { name: testing?.name ?? '' })" width="520" destroy-on-close>
    <TestPanel v-if="testing" :key="testing.id" :kind="testing.kind" :platform="platform" :input="() => ({ credential_id: testing!.id })" @tested="reload" />
  </el-dialog>
</template>

<style scoped>
.kinds {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(360px, 100%), 1fr));
  gap: var(--s-l);
}
.kind {
  display: flex;
  flex-direction: column;
  gap: var(--s-s);
}
.kind p {
  margin: 0;
}
.features,
.rows {
  list-style: none;
  margin: 0;
  padding: 0;
  display: flex;
  flex-direction: column;
  gap: var(--s-s);
}
.features li {
  display: flex;
  align-items: center;
  gap: var(--s-s);
}
.rows li {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: var(--s-s);
  border-top: 1px solid var(--el-border-color-lighter);
  padding-top: var(--s-s);
}
.what {
  display: flex;
  flex-direction: column;
  gap: var(--s-xxs);
  min-width: 0;
}
.problem {
  color: var(--tone-red);
}
</style>
