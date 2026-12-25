<script setup lang="ts">
// The conversations of one device or one app user. Only with the grant.
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import CursorPager from '@/components/CursorPager.vue'
import { useFormat } from '@/lib/format'
import { useCursorPage } from '@/lib/useCursorPage'
import '@/i18n/admin'

const props = defineProps<{ deviceId?: string; userId?: string }>()
const { t } = useI18n()
const fmt = useFormat()
const list = useCursorPage((cursor) => api.admin.conversations(props.userId ? { user_id: props.userId } : { device_id: props.deviceId }, { cursor }))
const { loading, error, reload, items, number, hasNext } = list
</script>

<template>
  <section class="card">
    <AsyncState :loading="loading" :error="error" :empty="!items.length" :empty-text="t('adm.talk.empty')" @retry="reload">
      <el-table :data="items">
        <el-table-column :label="t('adm.talk.started')" min-width="170">
          <template #default="{ row }">{{ fmt.dateTime(row.started_at) }}</template>
        </el-table-column>
        <el-table-column :label="t('adm.talk.ended')" min-width="170">
          <template #default="{ row }">{{ row.ended_at ? fmt.dateTime(row.ended_at) : t('adm.talk.ongoing') }}</template>
        </el-table-column>
        <el-table-column :label="t('adm.users.device')" min-width="160">
          <template #default="{ row }">{{ row.device_name || row.device_key }}</template>
        </el-table-column>
        <el-table-column :label="t('adm.talk.character')" min-width="130" prop="agent_name" />
        <el-table-column :label="t('adm.talk.turns')" width="90" prop="turn_count" />
        <el-table-column width="110" align="right">
          <template #default="{ row }">
            <router-link :to="`/platform/conversations/${encodeURIComponent(row.id)}`">{{ t('adm.talk.open') }}</router-link>
          </template>
        </el-table-column>
      </el-table>
      <CursorPager :number="number" :has-next="hasNext" @previous="list.previous" @next="list.next" />
    </AsyncState>
  </section>
</template>
