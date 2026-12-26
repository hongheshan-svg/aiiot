<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Alarm } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import PageHeader from '@/components/PageHeader.vue'
import { act } from '@/lib/actions'
import { alarmTone } from '@/lib/alarms'
import { useFormat } from '@/lib/format'
import { useLineWords } from '@/lib/lines'
import { devicePath } from '@/lib/paths'
import { ALARM_REFRESH_MS, useAutoRefresh } from '@/lib/refresh'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import type { Line } from '@/workspaces/types'
import AlarmRules from './AlarmRules.vue'

const props = defineProps<{ line: Line }>()
const { t } = useI18n()
const words = useLineWords()
const fmt = useFormat()
const session = useSession()
const which = ref<'active' | 'all'>('active')
const level = ref('')
const { data, loading, error, reload, refresh } = useAsync(() => api.alarms.list(props.line.categories, { all: which.value === 'all' }))
watch(which, () => reload())
useAutoRefresh(refresh, ALARM_REFRESH_MS)
const shown = computed(() => (data.value ?? []).filter((a) => !level.value || a.level === level.value))

// Counts of people, never names.
function pushed(p?: Alarm['push']) {
  const parts = (['sent', 'failed', 'waiting'] as const).filter((k) => p?.[k]).map((k) => t(`alarms.push_${k}`, { n: p![k] }))
  return parts.join(' · ') || '—'
}

async function acknowledge(id: string) {
  if (await act(() => api.alarms.acknowledge(id))) await reload()
}
</script>

<template>
  <PageHeader :title="t(`ws.${line.module.id}.menu.alarms`)" :subtitle="`${words.name(line)} · ${t('alarms.subtitle')}`">
    <el-radio-group v-model="which" :aria-label="t('alarms.title')">
      <el-radio-button value="active">{{ t('alarms.active') }}</el-radio-button>
      <el-radio-button value="all">{{ t('alarms.all') }}</el-radio-button>
    </el-radio-group>
    <el-radio-group v-model="level" :aria-label="t('alarms.level')">
      <el-radio-button value="">{{ t('alarms.all') }}</el-radio-button>
      <el-radio-button value="critical">{{ t('alarm.critical') }}</el-radio-button>
      <el-radio-button value="warning">{{ t('alarm.warning') }}</el-radio-button>
      <el-radio-button value="info">{{ t('alarm.info') }}</el-radio-button>
    </el-radio-group>
  </PageHeader>
  <div class="stack">
    <section class="card">
      <AsyncState :loading="loading && !data" :error="error" :empty="!shown.length" :empty-text="t('alarms.none')" @retry="reload">
        <el-table :data="shown">
          <el-table-column :label="t('alarms.level')" width="110">
            <template #default="{ row }"><el-tag :type="alarmTone[row.level as keyof typeof alarmTone]" disable-transitions>{{ t(`alarm.${row.level}`) }}</el-tag></template>
          </el-table-column>
          <el-table-column :label="t('alarms.what')" min-width="220">
            <template #default="{ row }">{{ row.title }}<el-tag v-if="!row.active" type="info" size="small" class="cleared">{{ t('alarm.cleared') }}</el-tag></template>
          </el-table-column>
          <el-table-column :label="t('alarms.device')" min-width="180">
            <template #default="{ row }"><router-link :to="devicePath(line.id, row.device_id)">{{ row.device_name }}</router-link></template>
          </el-table-column>
          <el-table-column :label="t('alarms.since')" min-width="120">
            <template #default="{ row }">{{ fmt.relative(row.started_at) }}</template>
          </el-table-column>
          <el-table-column :label="t('alarms.push')" min-width="160">
            <template #default="{ row }"><span class="muted">{{ pushed(row.push) }}</span></template>
          </el-table-column>
          <el-table-column min-width="130" align="right">
            <template #default="{ row }">
              <span v-if="row.acknowledged" class="muted">{{ t('alarms.acked') }}</span>
              <el-button v-else-if="session.can('alarm.manage')" size="small" @click="acknowledge(row.id)">{{ t('alarms.ack') }}</el-button>
              <span v-else class="muted">{{ t('alarm.unacknowledged') }}</span>
            </template>
          </el-table-column>
        </el-table>
      </AsyncState>
    </section>
    <AlarmRules :line="line" />
  </div>
</template>

<style scoped>
.cleared {
  margin-left: var(--s-xs);
}
</style>
