<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Credential, CredentialKind } from '@/api/admin'
import AsyncState from '@/components/AsyncState.vue'
import CursorPager from '@/components/CursorPager.vue'
import Denied from '@/components/Denied.vue'
import PageHeader from '@/components/PageHeader.vue'
import { act, confirmDanger } from '@/lib/actions'
import { useCursorPage } from '@/lib/useCursorPage'
import { useSession } from '@/stores/session'
import CredentialDialog from './CredentialDialog.vue'
import '@/i18n/admin'

const { t } = useI18n()
const session = useSession()

const kind = ref<'' | CredentialKind>('')
const list = useCursorPage((cursor) => api.admin.credentials({ kind: kind.value || undefined, cursor }))
const { loading, error, reload, items, number, hasNext } = list
watch(kind, list.restart)

const editing = ref<Credential | null>(null)
const open = ref(false)
function edit(c: Credential | null) {
  editing.value = c
  open.value = true
}
async function remove(c: Credential) {
  if (!(await confirmDanger(t('adm.cred.confirmDelete', { name: c.name }), t('common.delete')))) return
  if (await act(() => api.admin.removeCredential(c.id), t('adm.cred.deleted'))) await reload()
}
</script>

<template>
  <PageHeader :title="t('nav.credentials')" :subtitle="t('adm.cred.subtitle')">
    <el-radio-group v-model="kind" :aria-label="t('adm.cred.kind')">
      <el-radio-button value="">{{ t('adm.all') }}</el-radio-button>
      <el-radio-button v-for="k in ['asr', 'llm', 'tts']" :key="k" :value="k">{{ t(`adm.cred.kinds.${k}`) }}</el-radio-button>
    </el-radio-group>
    <el-button v-if="session.can('credential.manage')" type="primary" @click="edit(null)">{{ t('adm.cred.add') }}</el-button>
  </PageHeader>
  <Denied v-if="!session.can('credential.read')" />
  <section v-else class="card">
    <AsyncState :loading="loading" :error="error" :empty="!items.length" :empty-text="t('adm.cred.empty')" @retry="reload">
      <el-table :data="items">
        <el-table-column :label="t('adm.cred.name')" min-width="150" prop="name" />
        <el-table-column :label="t('adm.cred.kind')" min-width="140">
          <template #default="{ row }">{{ row.kind ? t(`adm.cred.kinds.${row.kind}`) : '' }}</template>
        </el-table-column>
        <el-table-column :label="t('adm.cred.provider')" min-width="130" prop="provider" />
        <el-table-column :label="t('adm.cred.secret')" width="90">
          <template #default="{ row }">{{ t(row.secret_set ? 'adm.cred.secretSet' : 'adm.cred.secretNone') }}</template>
        </el-table-column>
        <el-table-column :label="t('adm.cred.settings')" min-width="150">
          <template #default="{ row }"><span class="mono small">{{ row.config_fields.join(', ') || '—' }}</span></template>
        </el-table-column>
        <el-table-column :label="t('adm.cred.languages')" min-width="100">
          <template #default="{ row }">{{ row.languages.join(', ') || t('adm.cred.anyLanguage') }}</template>
        </el-table-column>
        <el-table-column :label="t('adm.status')" min-width="150">
          <template #default="{ row }">
            <el-tag :type="row.enabled ? 'success' : 'info'" disable-transitions>{{ t(row.enabled ? 'common.on' : 'common.off') }}</el-tag>
            <el-tag v-if="row.is_default" disable-transitions>{{ t('adm.cred.isDefault') }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="session.can('credential.manage')" min-width="160" align="right">
          <template #default="{ row }">
            <el-button size="small" @click="edit(row as Credential)">{{ t('common.edit') }}</el-button>
            <el-button size="small" type="danger" plain @click="remove(row as Credential)">{{ t('common.delete') }}</el-button>
          </template>
        </el-table-column>
      </el-table>
      <CursorPager :number="number" :has-next="hasNext" @previous="list.previous" @next="list.next" />
    </AsyncState>
  </section>
  <CredentialDialog v-model="open" :credential="editing" @saved="reload" />
</template>
