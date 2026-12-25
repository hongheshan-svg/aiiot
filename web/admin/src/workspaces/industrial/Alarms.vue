<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import PageHeader from '@/components/PageHeader.vue'
import { act } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { devicePath } from '@/lib/paths'
import { useAsync } from '@/lib/useAsync'
import type { Line } from '../types'

const props = defineProps<{ line: Line }>()
const { t } = useI18n()
const fmt = useFormat()
const { data, loading, error, reload } = useAsync(() => api.alarms.list(props.line.categories))
const level = ref('')
const shown = computed(() => (data.value ?? []).filter((a) => !level.value || a.level === level.value))

async function acknowledge(id: string) {
  if (await act(() => api.alarms.acknowledge(id))) await reload()
}
</script>

<template>
  <PageHeader :title="t('ws.industrial.menu.alarms')" :subtitle="t('ws.industrial.alarms.subtitle')">
    <el-radio-group v-model="level" :aria-label="t('ws.industrial.alarms.level')">
      <el-radio-button value="">{{ t('ws.industrial.alarms.all') }}</el-radio-button>
      <el-radio-button value="critical">{{ t('alarm.critical') }}</el-radio-button>
      <el-radio-button value="warning">{{ t('alarm.warning') }}</el-radio-button>
    </el-radio-group>
  </PageHeader>
  <div class="stack">
    <section class="card">
      <AsyncState :loading="loading && !data" :error="error" :empty="!shown.length" :empty-text="t('ws.industrial.alarms.none')" @retry="reload">
        <el-table :data="shown">
          <el-table-column :label="t('ws.industrial.alarms.level')" width="110">
            <template #default="{ row }"><el-tag :type="row.level === 'critical' ? 'danger' : 'warning'" disable-transitions>{{ t(`alarm.${row.level}`) }}</el-tag></template>
          </el-table-column>
          <el-table-column :label="t('ws.industrial.alarms.title')" prop="title" min-width="220" />
          <el-table-column :label="t('ws.industrial.alarms.device')" min-width="180">
            <template #default="{ row }"><router-link :to="devicePath(line.id, row.device_id)">{{ row.device_name }}</router-link></template>
          </el-table-column>
          <el-table-column :label="t('ws.industrial.alarms.since')" min-width="120">
            <template #default="{ row }">{{ fmt.relative(row.started_at) }}</template>
          </el-table-column>
          <el-table-column min-width="130" align="right">
            <template #default="{ row }">
              <span v-if="row.acknowledged" class="muted">{{ t('ws.industrial.alarms.acked') }}</span>
              <el-button v-else size="small" @click="acknowledge(row.id)">{{ t('ws.industrial.alarms.ack') }}</el-button>
            </template>
          </el-table-column>
        </el-table>
      </AsyncState>
    </section>
    <section class="card">
      <div class="card-head"><h2>{{ t('ws.industrial.alarms.rulesTitle') }}</h2></div>
      <p class="muted">{{ t('ws.industrial.alarms.rulesNote') }}</p>
    </section>
  </div>
</template>
