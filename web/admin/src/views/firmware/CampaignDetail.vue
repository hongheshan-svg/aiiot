<script setup lang="ts">
// One campaign: how far it is, why it failed where it did, device by device.
// Reads again by itself while anything of it is under way.
import { ElMessage } from 'element-plus'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api } from '@/api'
import type { Campaign, Progress, Upgrade, UpgradeState } from '@/api/firmware'
import AsyncState from '@/components/AsyncState.vue'
import CursorPager from '@/components/CursorPager.vue'
import Denied from '@/components/Denied.vue'
import PageHeader from '@/components/PageHeader.vue'
import { act, confirmDanger } from '@/lib/actions'
import { campaignName, campaignTone, firmwareError, upgradeError, upgradeTone } from '@/lib/firmware'
import { useFormat } from '@/lib/format'
import { useCurrentLine } from '@/lib/lines'
import { devicePath, linePath } from '@/lib/paths'
import { DEVICE_REFRESH_MS, useAutoRefresh } from '@/lib/refresh'
import { useAsync } from '@/lib/useAsync'
import { useCursorPage } from '@/lib/useCursorPage'
import { useSession } from '@/stores/session'
import '@/i18n/firmware'

const { t } = useI18n()
const fmt = useFormat()
const route = useRoute()
const session = useSession()
const line = useCurrentLine()
const id = String(route.params.id)
const read = session.can('firmware.read')
const manage = computed(() => session.can('firmware.manage'))

const { data: campaign, loading, error, reload, refresh } = useAsync(() => api.firmware.campaign(id))

const STATES: UpgradeState[] = ['pending', 'offered', 'downloading', 'succeeded', 'unverified', 'failed', 'cancelled']
const state = ref<UpgradeState | ''>('')
const names = new Map<string, string>()
const devices = useCursorPage(async (cursor) => {
  const page = await api.firmware.campaignDevices(id, { status: state.value || undefined, cursor })
  await Promise.all(page.items.filter((u) => !names.has(u.device_id)).map(async (u) => {
    try {
      names.set(u.device_id, (await api.devices.get(u.device_id)).name)
    } catch {
      // A device that is gone keeps its id.
    }
  }))
  return page
})
const nameOf = (u: Upgrade) => names.get(u.device_id) ?? u.device_id

useAutoRefresh(async () => {
  if (campaign.value?.status === 'running' || campaign.value?.status === 'paused') await Promise.all([refresh(), devices.refresh()])
}, DEVICE_REFRESH_MS)

const progress = computed<Progress | undefined>(() => campaign.value?.progress)
const bars = computed(() => {
  const p = progress.value
  if (!p) return []
  const counts = STATES.map((s) => ({ state: s, count: p[s] }))
  const all = counts.reduce((n, c) => n + c.count, 0)
  return counts.filter((c) => c.count).map((c) => ({ ...c, share: Math.round((c.count / all) * 100) }))
})
const failures = computed(() => Object.entries(progress.value?.failures ?? {}).sort((a, b) => b[1] - a[1]))

const CONFIRM = { start: 'confirmStart', pause: 'confirmPause', resume: 'confirmResume', end: 'confirmEnd' } as const
async function run(action: keyof typeof CONFIRM) {
  const c = campaign.value!
  if (!(await confirmDanger(t(`fw.campaign.${CONFIRM[action]}`, { name: campaignName(c) }), t(`fw.campaign.${action}`)))) return
  if (await act(() => api.firmware.act(id, action))) await Promise.all([reload(), devices.reload()])
}

const editing = ref<'percent' | 'rule' | null>(null)
const form = reactive({ percent: 0, failure_percent: 20, failure_minimum: 10 })
const problem = ref('')
function edit(what: 'percent' | 'rule') {
  const c = campaign.value!
  Object.assign(form, { percent: c.percent, failure_percent: c.failure_percent, failure_minimum: c.failure_minimum })
  problem.value = ''
  editing.value = what
}
async function save() {
  try {
    await api.firmware.updateCampaign(id, editing.value === 'percent'
      ? { percent: form.percent }
      : { failure_percent: form.failure_percent, failure_minimum: form.failure_minimum })
    ElMessage.success(t('fw.saved'))
    editing.value = null
    await reload()
  } catch (e) {
    problem.value = firmwareError(e)
  }
}
const whom = (c: Campaign) =>
  c.target === 'percent' ? t('fw.campaign.share', { n: c.percent })
  : c.target === 'devices' ? t('fw.campaign.listed', { n: c.device_ids.length })
  : t('fw.campaign.target.all')
function filter() {
  devices.restart()
}
</script>

<template>
  <Denied v-if="!read" />
  <AsyncState v-else :loading="loading && !campaign" :error="error" :rows="8" @retry="reload">
    <div v-if="campaign && line" class="stack">
      <PageHeader :title="campaignName(campaign)">
        <template #crumbs>
          <el-breadcrumb separator="/">
            <el-breadcrumb-item :to="{ path: linePath(line.id, 'firmware'), query: { tab: 'campaigns' } }">{{ t('fw.tabs.campaigns') }}</el-breadcrumb-item>
            <el-breadcrumb-item>{{ campaignName(campaign) }}</el-breadcrumb-item>
          </el-breadcrumb>
        </template>
        <el-tag :type="campaignTone[campaign.status]" disable-transitions>{{ t(`fw.campaign.status.${campaign.status}`) }}</el-tag>
        <template v-if="manage">
          <el-button v-if="campaign.status === 'draft'" type="primary" @click="run('start')">{{ t('fw.campaign.start') }}</el-button>
          <el-button v-if="campaign.status === 'running'" @click="run('pause')">{{ t('fw.campaign.pause') }}</el-button>
          <el-button v-if="campaign.status === 'paused'" type="primary" @click="run('resume')">{{ t('fw.campaign.resume') }}</el-button>
          <el-button v-if="campaign.status !== 'done'" type="danger" plain @click="run('end')">{{ t('fw.campaign.end') }}</el-button>
        </template>
      </PageHeader>

      <el-alert v-if="campaign.pause_reason === 'failure_rate'" type="error" show-icon :closable="false" :title="t('fw.campaign.autoPaused', { f: campaign.failure_percent })">
        {{ t('fw.campaign.autoPausedDo') }}
      </el-alert>
      <el-alert v-else-if="campaign.pause_reason === 'withdrawn'" type="warning" show-icon :closable="false" :title="t('fw.campaign.withdrawnPause')" />
      <el-alert v-if="campaign.status !== 'done'" type="info" show-icon :closable="false" :title="t('fw.campaign.noFinish')" />

      <section class="card">
        <dl class="facts">
          <dt>{{ t('fw.campaign.firmware') }}</dt>
          <dd class="num">{{ campaign.firmware.version }} · {{ campaign.firmware.board_type || t('fw.allBoards') }}</dd>
          <dt>{{ t('fw.campaign.whom') }}</dt>
          <dd>{{ whom(campaign) }}<template v-if="campaign.reinstall"> · {{ t('fw.campaign.reinstall') }}</template></dd>
          <dt>{{ t('fw.campaign.steps.how') }}</dt>
          <dd>
            {{ campaign.window_start ? t('fw.campaign.between', { from: campaign.window_start, to: campaign.window_end, zone: campaign.timezone }) : t('fw.campaign.anyTime') }} ·
            {{ t(campaign.restart ? 'fw.campaign.restartNow' : 'fw.campaign.restartLater') }}
          </dd>
          <dt>{{ t('fw.campaign.rule') }}</dt>
          <dd>{{ t('fw.campaign.pauseRule') }} {{ campaign.failure_percent }}{{ t('fw.campaign.pauseAfter') }} {{ campaign.failure_minimum }} {{ t('fw.campaign.pauseEnd') }}</dd>
        </dl>
        <div v-if="manage && campaign.status !== 'done'" class="row wrap edit">
          <el-button v-if="campaign.target === 'percent' && campaign.percent < 100" @click="edit('percent')">{{ t('fw.campaign.widen') }}</el-button>
          <el-button @click="edit('rule')">{{ t('fw.campaign.editRule') }}</el-button>
        </div>
      </section>

      <section class="card">
        <div class="card-head">
          <h2>{{ t('fw.campaign.progress') }}</h2>
          <span v-if="campaign.status === 'running'" class="muted small">{{ t('fw.campaign.refreshing') }}</span>
        </div>
        <p v-if="!bars.length" class="muted">{{ t('fw.campaign.noneYet') }}</p>
        <template v-else>
          <div v-for="bar in bars" :key="bar.state" class="bar">
            <span>{{ t(`fw.upgrade.state.${bar.state}`) }}</span>
            <el-progress
              :percentage="bar.share" :status="bar.state === 'failed' ? 'exception' : bar.state === 'succeeded' ? 'success' : undefined"
              :show-text="false" :aria-label="t(`fw.upgrade.state.${bar.state}`)"
            />
            <span class="num">{{ bar.count }}</span>
          </div>
          <p class="small muted">{{ t('fw.campaign.tried', { n: progress?.tried ?? 0, m: progress?.unsuccessful ?? 0 }) }}</p>
        </template>
        <div class="stack">
          <el-alert v-if="progress?.insecure_link" type="warning" show-icon :closable="false" :title="t('fw.campaign.insecure', { n: progress.insecure_link })" />
          <el-alert v-if="progress?.unusable_address" type="warning" show-icon :closable="false" :title="t('fw.campaign.unusable', { n: progress.unusable_address })" />
          <el-alert v-if="progress?.unverified" type="info" show-icon :closable="false" :title="t('fw.campaign.unverified', { n: progress.unverified })" />
        </div>
        <template v-if="failures.length">
          <h3>{{ t('fw.campaign.failures') }}</h3>
          <dl class="facts">
            <template v-for="[code, n] in failures" :key="code">
              <dt>{{ upgradeError(code) }}</dt>
              <dd class="num">{{ n }}</dd>
            </template>
          </dl>
        </template>
      </section>

      <section class="card">
        <div class="card-head">
          <h2>{{ t('fw.campaign.devices') }}</h2>
          <el-select v-model="state" class="pick" :empty-values="[null, undefined]" :aria-label="t('fw.upgrade.status')" @change="filter">
            <el-option value="" :label="t('fw.campaign.anyState')" />
            <el-option v-for="s in STATES" :key="s" :value="s" :label="t(`fw.upgrade.state.${s}`)" />
          </el-select>
        </div>
        <p class="muted small">{{ t('fw.campaign.listNote') }}</p>
        <AsyncState :loading="devices.loading.value && !devices.data.value" :error="devices.error.value" :empty="!devices.items.value.length" :empty-text="t('fw.campaign.noDevices')" @retry="devices.reload">
          <el-table :data="devices.items.value" row-key="id">
            <el-table-column :label="t('fw.upgrade.device')" min-width="170">
              <template #default="{ row }"><router-link v-if="row.device_id" :to="{ path: devicePath(line.id, row.device_id), query: { tab: 'upgrade' } }">{{ nameOf(row as Upgrade) }}</router-link></template>
            </el-table-column>
            <el-table-column :label="t('fw.upgrade.from')" prop="from_version" min-width="90" />
            <el-table-column :label="t('fw.upgrade.status')" min-width="150">
              <template #default="{ row }"><el-tag v-if="row.status" :type="upgradeTone[row.status as UpgradeState]" disable-transitions>{{ t(`fw.upgrade.state.${row.status}`) }}</el-tag></template>
            </el-table-column>
            <el-table-column :label="t('fw.upgrade.reason')" min-width="200">
              <template #default="{ row }">{{ row.error ? upgradeError(row.error) : '—' }}</template>
            </el-table-column>
            <el-table-column :label="t('fw.upgrade.attempts')" prop="attempts" width="90" />
            <el-table-column :label="t('fw.upgrade.time')" min-width="170">
              <template #default="{ row }">{{ fmt.dateTime(row.finished_at ?? row.offered_at ?? row.requested_at) }}</template>
            </el-table-column>
          </el-table>
          <CursorPager :number="devices.number.value" :has-next="devices.hasNext.value" @previous="devices.previous" @next="devices.next" />
        </AsyncState>
      </section>

      <el-dialog :model-value="!!editing" :title="t(editing === 'percent' ? 'fw.campaign.widenTitle' : 'fw.campaign.rule')" width="min(460px, 94vw)" @close="editing = null">
        <el-form label-position="top" @submit.prevent="save">
          <el-form-item v-if="editing === 'percent'" :label="t('fw.campaign.percent')">
            <el-input-number v-model="form.percent" :min="campaign.percent" :max="100" :aria-label="t('fw.campaign.percent')" />
            <p class="muted small">{{ t('fw.campaign.widenHint') }}</p>
          </el-form-item>
          <template v-else>
            <el-form-item :label="`${t('fw.campaign.pauseRule')} … %`">
              <el-input-number v-model="form.failure_percent" :min="0" :max="100" :aria-label="t('fw.campaign.pauseRule')" />
            </el-form-item>
            <el-form-item :label="`… ${t('fw.campaign.pauseEnd')}`">
              <el-input-number v-model="form.failure_minimum" :min="1" :aria-label="t('fw.campaign.pauseEnd')" />
            </el-form-item>
          </template>
        </el-form>
        <el-alert v-if="problem" class="multiline" type="error" :closable="false" :title="problem" />
        <template #footer>
          <el-button @click="editing = null">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" @click="save">{{ t('common.save') }}</el-button>
        </template>
      </el-dialog>
    </div>
  </AsyncState>
</template>

<style scoped>
.wrap {
  flex-wrap: wrap;
}
.card h3 {
  margin: var(--s-l) 0 var(--s-xs);
  font-size: 14px;
}
.edit {
  margin-top: var(--s-m);
}
.bar {
  display: grid;
  grid-template-columns: minmax(0, 9em) minmax(60px, 1fr) 3em;
  align-items: center;
  gap: var(--s-s);
  margin-bottom: var(--s-xs);
}
.pick {
  width: 190px;
}
</style>
