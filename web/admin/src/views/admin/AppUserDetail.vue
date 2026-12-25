<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import CursorPager from '@/components/CursorPager.vue'
import Denied from '@/components/Denied.vue'
import PageHeader from '@/components/PageHeader.vue'
import { act, confirmDanger } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { findPath } from '@/lib/paths'
import { useAsync } from '@/lib/useAsync'
import { useCursorPage } from '@/lib/useCursorPage'
import { useSession } from '@/stores/session'
import '@/i18n/admin'

const { t } = useI18n()
const fmt = useFormat()
const router = useRouter()
const session = useSession()
const id = String(useRoute().params.id)

const { data: user, loading, error, reload } = useAsync(() => api.admin.appUser(id))
const devices = useCursorPage((cursor) => api.admin.appUserDevices(id, { cursor }))
const { items, number, hasNext, loading: devicesLoading, error: devicesError, reload: reloadDevices } = devices

async function setStatus(status: 'active' | 'disabled') {
  if (!(await confirmDanger(t(status === 'disabled' ? 'adm.users.confirmDisable' : 'adm.users.confirmEnable'), t(status === 'disabled' ? 'adm.users.disable' : 'adm.users.enable')))) return
  if (await act(() => api.admin.setAppUserStatus(id, status), t('common.saved'))) await reload()
}

// One confirmed deletion has one key, so that trying again cannot be a second one.
let attempt = ''
const erasing = ref(false)

async function erase() {
  try {
    await ElMessageBox.prompt(`${t('adm.users.eraseWhat')}\n\n${t('adm.users.eraseCannot')}\n\n${t('adm.users.eraseType')}${t('adm.textSeparator')}${id}`, t('adm.users.erase'), {
      type: 'error',
      customClass: 'multiline',
      confirmButtonText: t('adm.users.eraseConfirm'),
      confirmButtonClass: 'el-button--danger',
      cancelButtonText: t('common.cancel'),
      inputPlaceholder: t('adm.users.userId'),
      inputValidator: (v: string) => v === id || t('adm.users.eraseType'),
    })
  } catch {
    return
  }
  attempt ||= crypto.randomUUID()
  erasing.value = true
  const done = await act(() => api.admin.eraseAppUser(id, id, attempt))
  erasing.value = false
  if (!done) return
  ElMessage.success(t('adm.users.erased'))
  await router.replace('/platform/app-users')
}
</script>

<template>
  <PageHeader :title="user?.nickname || t('adm.users.profile')">
    <template #crumbs><router-link to="/platform/app-users" class="small">{{ t('adm.users.back') }}</router-link></template>
    <router-link v-if="user" :to="{ path: '/platform/conversations', query: { user: id } }">
      <el-button>{{ t('adm.users.conversations') }}</el-button>
    </router-link>
  </PageHeader>
  <Denied v-if="!session.can('app_user.read')" />
  <AsyncState v-else :loading="loading && !user" :error="error" @retry="reload">
    <div v-if="user" class="stack">
      <section class="card">
        <div class="card-head">
          <h2>{{ t('adm.users.profile') }}</h2>
          <template v-if="session.can('app_user.manage')">
            <el-button v-if="user.status === 'active'" @click="setStatus('disabled')">{{ t('adm.users.disable') }}</el-button>
            <el-button v-else type="primary" @click="setStatus('active')">{{ t('adm.users.enable') }}</el-button>
          </template>
        </div>
        <dl class="facts">
          <dt>{{ t('adm.users.userId') }}</dt>
          <dd class="mono">{{ user.id }}</dd>
          <dt>{{ t('adm.status') }}</dt>
          <dd>{{ t(`adm.users.statuses.${user.status}`) }}</dd>
          <dt>{{ t('adm.users.phone') }}</dt>
          <dd class="num">{{ user.phone ?? '—' }}</dd>
          <dt>{{ t('adm.users.email') }}</dt>
          <dd>{{ user.email ?? '—' }}</dd>
          <dt>{{ t('adm.users.locale') }}</dt>
          <dd>{{ user.locale || '—' }}</dd>
          <dt>{{ t('adm.users.country') }}</dt>
          <dd>{{ user.country || '—' }}</dd>
          <dt>{{ t('adm.users.registered') }}</dt>
          <dd>{{ fmt.dateTime(user.created_at) }}</dd>
          <dt>{{ t('adm.users.lastLogin') }}</dt>
          <dd>{{ fmt.dateTime(user.last_login_at) }}</dd>
          <template v-if="user.disabled_at">
            <dt>{{ t('adm.users.disabledAt') }}</dt>
            <dd>{{ fmt.dateTime(user.disabled_at) }}</dd>
          </template>
        </dl>
        <p class="small muted">{{ t('adm.users.disableNote') }}</p>
      </section>

      <section class="card">
        <div class="card-head"><h2>{{ t('adm.users.theirDevices') }}</h2></div>
        <AsyncState :loading="devicesLoading" :error="devicesError" :empty="!items.length" :empty-text="t('adm.users.noDevices')" @retry="reloadDevices">
          <el-table :data="items">
            <el-table-column :label="t('adm.users.device')" min-width="180">
              <template #default="{ row }"><router-link :to="findPath(row.device.id)">{{ row.device.name || row.device.serial_number || row.device.device_key }}</router-link></template>
            </el-table-column>
            <el-table-column :label="t('adm.overview.product')" min-width="150">
              <template #default="{ row }">{{ row.device.product_name }}</template>
            </el-table-column>
            <el-table-column :label="t('adm.users.role')" width="110">
              <template #default="{ row }">{{ row.role ? t(`adm.users.roles.${row.role}`) : '' }}</template>
            </el-table-column>
          </el-table>
          <CursorPager :number="number" :has-next="hasNext" @previous="devices.previous" @next="devices.next" />
        </AsyncState>
      </section>

      <section v-if="session.can('app_user.erase')" class="card danger">
        <div class="card-head"><h2>{{ t('adm.users.erase') }}</h2></div>
        <p>{{ t('adm.users.eraseNote') }}</p>
        <p class="small muted">{{ t('adm.users.eraseWhat') }}</p>
        <el-button type="danger" :loading="erasing" @click="erase">{{ t('adm.users.eraseButton') }}</el-button>
      </section>
    </div>
  </AsyncState>
</template>

<style scoped>
.danger {
  border: 1px solid var(--el-color-danger);
}
.danger h2 {
  color: var(--c-alert-text);
}
</style>
