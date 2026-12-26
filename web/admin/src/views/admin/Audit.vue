<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { AuditEntry, AuditQuery } from '@/api/admin'
import AsyncState from '@/components/AsyncState.vue'
import CursorPager from '@/components/CursorPager.vue'
import Denied from '@/components/Denied.vue'
import PageHeader from '@/components/PageHeader.vue'
import { useFormat } from '@/lib/format'
import { useCursorPage } from '@/lib/useCursorPage'
import { useSession } from '@/stores/session'
import '@/i18n/admin'

const { t } = useI18n()
const fmt = useFormat()
const session = useSession()

const empty = () => ({ actor_type: '' as '' | AuditEntry['actor_type'], actor_id: '', action: '', target_type: '', target_id: '', outcome: '' as '' | AuditEntry['outcome'] })
const form = reactive(empty())
const range = ref<[Date, Date] | null>(null)
let applied: AuditQuery = {}
const list = useCursorPage((cursor) => api.admin.auditLogs({ ...applied, cursor }))
const { loading, error, reload, items, number, hasNext } = list

/** The API names console accounts of the tenant only; anybody else is told by kind. */
// The table draws its columns once on an empty row, which has no kind.
const actorKind = (row: AuditEntry) => (row.actor_type ? t(row.actor_type === 'admin' ? 'adm.audit.outsider' : `adm.audit.actors.${row.actor_type}`) : '')

function search() {
  applied = Object.fromEntries(Object.entries(form).map(([k, v]) => [k, v.trim() || undefined]))
  if (range.value) {
    applied.from = range.value[0].toISOString()
    applied.to = range.value[1].toISOString()
  }
  list.restart()
}
function clear() {
  Object.assign(form, empty())
  range.value = null
  search()
}
</script>

<template>
  <PageHeader :title="t('nav.audit')" :subtitle="t('adm.audit.subtitle')" />
  <Denied v-if="!session.can('audit.read')" />
  <div v-else class="stack">
    <form class="card filters" @submit.prevent="search">
      <el-select v-model="form.actor_type" clearable :placeholder="t('adm.audit.actorType')" :aria-label="t('adm.audit.actorType')">
        <el-option v-for="a in ['admin', 'user', 'system']" :key="a" :value="a" :label="t(`adm.audit.actors.${a}`)" />
      </el-select>
      <el-input v-model="form.actor_id" :placeholder="t('adm.audit.actorId')" :aria-label="t('adm.audit.actorId')" />
      <el-input v-model="form.action" :placeholder="t('adm.audit.action')" :aria-label="t('adm.audit.action')" />
      <el-input v-model="form.target_type" :placeholder="t('adm.audit.targetType')" :aria-label="t('adm.audit.targetType')" />
      <el-input v-model="form.target_id" :placeholder="t('adm.audit.targetId')" :aria-label="t('adm.audit.targetId')" />
      <el-select v-model="form.outcome" clearable :placeholder="t('adm.audit.outcome')" :aria-label="t('adm.audit.outcome')">
        <el-option v-for="o in ['success', 'failure']" :key="o" :value="o" :label="t(`adm.audit.outcomes.${o}`)" />
      </el-select>
      <el-date-picker
        v-model="range" class="range" type="datetimerange" :start-placeholder="t('adm.audit.from')" :end-placeholder="t('adm.audit.to')"
        :aria-label="t('adm.audit.range')"
      />
      <div class="row">
        <el-button type="primary" native-type="submit">{{ t('adm.audit.search') }}</el-button>
        <el-button @click="clear">{{ t('common.clearFilters') }}</el-button>
      </div>
    </form>
    <section class="card">
      <AsyncState :loading="loading" :error="error" :empty="!items.length" :empty-text="t('adm.audit.empty')" @retry="reload">
        <el-table :data="items" row-key="id">
          <el-table-column type="expand">
            <template #default="{ row }">
              <dl class="facts detail">
                <dt>{{ t('adm.audit.actorId') }}</dt>
                <dd class="mono">{{ row.actor_id || '—' }}</dd>
                <dt>{{ t('adm.audit.targetId') }}</dt>
                <dd class="mono">{{ row.target_id || '—' }}</dd>
                <dt>{{ t('adm.audit.ip') }}</dt>
                <dd class="mono">{{ row.ip || '—' }}</dd>
                <dt>{{ t('adm.audit.detail') }}</dt>
                <dd><pre class="mono small">{{ JSON.stringify(row.detail, null, 2) }}</pre></dd>
              </dl>
            </template>
          </el-table-column>
          <el-table-column :label="t('adm.time')" min-width="170">
            <template #default="{ row }">{{ fmt.dateTime(row.created_at) }}</template>
          </el-table-column>
          <el-table-column :label="t('adm.audit.actor')" min-width="160">
            <template #default="{ row }">
              <span v-if="row.actor_name">{{ row.actor_name }}</span>
              <template v-else>
                <span>{{ actorKind(row as AuditEntry) }}</span>
                <span v-if="row.actor_id && row.actor_type !== 'system'" class="tiny muted mono id" :title="row.actor_id">{{ row.actor_id.slice(-8) }}</span>
              </template>
            </template>
          </el-table-column>
          <el-table-column :label="t('adm.audit.actionColumn')" min-width="190">
            <template #default="{ row }"><span class="mono small">{{ row.action }}</span></template>
          </el-table-column>
          <el-table-column :label="t('adm.audit.target')" min-width="140" prop="target_type" />
          <el-table-column :label="t('adm.audit.outcome')" width="100">
            <template #default="{ row }">
              <el-tag :type="row.outcome === 'success' ? 'success' : 'danger'" disable-transitions>{{ row.outcome ? t(`adm.audit.outcomes.${row.outcome}`) : '' }}</el-tag>
            </template>
          </el-table-column>
        </el-table>
        <CursorPager :number="number" :has-next="hasNext" @previous="list.previous" @next="list.next" />
      </AsyncState>
    </section>
  </div>
</template>

<style scoped>
.filters {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
  gap: var(--s-m);
}
.filters :deep(.el-date-editor) {
  grid-column: span 2;
  box-sizing: border-box;
  width: 100%;
  min-width: 0;
}
.id {
  display: block;
}
.detail {
  padding: 0 var(--s-l);
}
pre {
  margin: 0;
  white-space: pre-wrap;
}
</style>
