<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { api } from '@/api'
import type { Account } from '@/api/admin'
import type { Role } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import CursorPager from '@/components/CursorPager.vue'
import Denied from '@/components/Denied.vue'
import PageHeader from '@/components/PageHeader.vue'
import { act, confirmDanger } from '@/lib/actions'
import { errorText, fieldErrors } from '@/lib/errors'
import { useFormat } from '@/lib/format'
import { useCursorPage } from '@/lib/useCursorPage'
import { useSession } from '@/stores/session'
import '@/i18n/admin'

const { t } = useI18n()
const fmt = useFormat()
const session = useSession()
const manage = computed(() => session.can('account.manage'))

const scope = ref<'tenant' | 'platform'>('tenant')
const list = useCursorPage((cursor) => api.admin.accounts({ cursor, platform: scope.value === 'platform' }))
const { loading, error, reload, items, number, hasNext } = list
watch(scope, list.restart)

/** The roles this account may give, in the list being looked at. */
const roles = computed<Role[]>(() => {
  if (scope.value === 'platform') return ['platform_admin']
  return session.isPlatform ? ['tenant_admin', 'operator', 'viewer'] : ['operator', 'viewer']
})
const self = (a: Account) => a.id === session.user?.id
const may = (a: Account) => manage.value && !self(a) && roles.value.includes(a.role)
/** The permissions no role holds, each granted to single accounts. */
const GRANTS = [
  { code: 'conversation.read', label: 'adm.accounts.mayRead', give: 'adm.accounts.confirmGrant', take: 'adm.accounts.confirmRevoke' },
  { code: 'wake_recording.export', label: 'adm.accounts.mayExport', give: 'adm.accounts.confirmGrantExport', take: 'adm.accounts.confirmRevokeExport' },
] as const

async function update(a: Account, patch: Parameters<typeof api.admin.updateAccount>[1], done: string) {
  if (!(await act(() => api.admin.updateAccount(a.id, patch, !a.tenant_id), done))) return
  // What this account may do has changed: ask again.
  if (self(a)) await session.refresh()
  await reload()
}

async function toggleGrant(a: Account, grant: (typeof GRANTS)[number]) {
  const give = !a.grants.includes(grant.code)
  if (!(await confirmDanger(t(give ? grant.give : grant.take, { name: a.username }), t(give ? 'adm.accounts.grant' : 'adm.accounts.revoke')))) return
  const grants = give ? [...a.grants, grant.code] : a.grants.filter((g) => g !== grant.code)
  await update(a, { grants }, t(give ? 'adm.accounts.granted' : 'adm.accounts.revoked'))
}
async function toggleStatus(a: Account) {
  if (a.status === 'active' && !(await confirmDanger(t('adm.accounts.confirmDisable', { name: a.username }), t('adm.accounts.disable')))) return
  await update(a, { status: a.status === 'active' ? 'disabled' : 'active' }, t('common.saved'))
}
async function setRole(a: Account, role: Role) {
  if (!(await confirmDanger(t('adm.accounts.confirmRole', { name: a.username, role: t(`role.${role}`) }), t('common.confirm')))) return
  await update(a, { role }, t('common.saved'))
}

const open = ref(false)
const form = reactive({ username: '', email: '', password: '', role: 'operator' as Role })
const errors = ref<Record<string, string>>({})
const problem = ref('')
watch(open, () => {
  Object.assign(form, { username: '', email: '', password: '', role: roles.value.at(-1) })
  errors.value = {}
  problem.value = ''
})
async function create() {
  errors.value = {}
  problem.value = ''
  if (!form.username || !form.password) return void (problem.value = t('adm.accounts.required'))
  try {
    await api.admin.createAccount({ username: form.username, password: form.password, role: form.role, email: form.email || undefined }, scope.value === 'platform')
    ElMessage.success(t('adm.accounts.created'))
    open.value = false
    await reload()
  } catch (e) {
    errors.value = fieldErrors(e)
    problem.value = errorText(e)
  }
}
</script>

<template>
  <PageHeader :title="t('nav.admins')" :subtitle="t('adm.accounts.subtitle')">
    <el-radio-group v-if="session.isPlatform" v-model="scope" :aria-label="t('adm.accounts.scope')">
      <el-radio-button value="tenant">{{ t('adm.accounts.tenantScope') }}</el-radio-button>
      <el-radio-button value="platform">{{ t('adm.accounts.platformScope') }}</el-radio-button>
    </el-radio-group>
    <el-button v-if="manage" type="primary" @click="open = true">{{ t('adm.accounts.add') }}</el-button>
  </PageHeader>
  <Denied v-if="!session.can('account.read')" />
  <section v-else class="card">
    <AsyncState :loading="loading" :error="error" :empty="!items.length" :empty-text="t('adm.accounts.empty')" @retry="reload">
      <el-table :data="items">
        <el-table-column :label="t('adm.accounts.username')" min-width="170">
          <template #default="{ row }">
            <span class="wrap-any">{{ row.username }}</span>
            <el-tag v-if="self(row as Account)" size="small" type="info">{{ t('adm.accounts.self') }}</el-tag>
            <span v-if="row.email" class="tiny muted block">{{ row.email }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('adm.accounts.role')" min-width="170">
          <template #default="{ row }">
            <el-select v-if="may(row as Account) && roles.length > 1" :model-value="row.role" :aria-label="`${t('adm.accounts.role')} ${row.username}`" @update:model-value="(r: Role) => setRole(row as Account, r)">
              <el-option v-for="r in roles" :key="r" :value="r" :label="t(`role.${r}`)" />
            </el-select>
            <span v-else-if="row.role">{{ t(`role.${row.role}`) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('adm.status')" width="100">
          <template #default="{ row }">
            <el-tag :type="row.status === 'active' ? 'success' : 'info'" disable-transitions>{{ row.status ? t(`adm.accounts.statuses.${row.status}`) : '' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column v-for="grant in GRANTS" :key="grant.code" :label="t(grant.label)" min-width="190">
          <template #default="{ row }">
            <span class="row">
              <el-tag v-if="row.grants?.includes(grant.code)" type="warning" disable-transitions>{{ t('adm.accounts.granted') }}</el-tag>
              <span v-else class="muted">{{ t('adm.none') }}</span>
              <el-button
                v-if="manage" size="small" :aria-label="`${t(row.grants?.includes(grant.code) ? 'adm.accounts.revoke' : 'adm.accounts.grant')} ${t(grant.label)} ${row.username}`"
                @click="toggleGrant(row as Account, grant)"
              >
                {{ t(row.grants?.includes(grant.code) ? 'adm.accounts.revoke' : 'adm.accounts.grant') }}
              </el-button>
            </span>
          </template>
        </el-table-column>
        <el-table-column :label="t('adm.accounts.lastLogin')" min-width="140">
          <template #default="{ row }">{{ fmt.relative(row.last_login_at) }}</template>
        </el-table-column>
        <el-table-column v-if="manage" width="110" align="right">
          <template #default="{ row }">
            <el-button v-if="may(row as Account)" size="small" @click="toggleStatus(row as Account)">{{ t(row.status === 'active' ? 'adm.accounts.disable' : 'adm.accounts.enable') }}</el-button>
          </template>
        </el-table-column>
      </el-table>
      <CursorPager :number="number" :has-next="hasNext" @previous="list.previous" @next="list.next" />
    </AsyncState>
  </section>

  <el-dialog v-model="open" :title="t('adm.accounts.add')" width="480">
    <el-form label-position="top" autocomplete="off" @submit.prevent="create">
      <el-alert v-if="problem" type="error" :title="problem" :closable="false" show-icon />
      <el-form-item :label="t('adm.accounts.username')" :error="errors.username">
        <el-input v-model="form.username" autocomplete="off" />
        <span class="small muted">{{ t('adm.accounts.usernameHint') }}</span>
      </el-form-item>
      <el-form-item :label="t('adm.accounts.email')" :error="errors.email"><el-input v-model="form.email" autocomplete="off" /></el-form-item>
      <el-form-item :label="t('adm.accounts.password')" :error="errors.password">
        <el-input v-model="form.password" type="password" autocomplete="new-password" />
        <span class="small muted">{{ t('adm.accounts.passwordHint') }}</span>
      </el-form-item>
      <el-form-item :label="t('adm.accounts.role')" :error="errors.role">
        <el-select v-model="form.role">
          <el-option v-for="r in roles" :key="r" :value="r" :label="t(`role.${r}`)" />
        </el-select>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="open = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" @click="create">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.block {
  display: block;
}
</style>
