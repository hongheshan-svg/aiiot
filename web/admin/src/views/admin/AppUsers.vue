<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api } from '@/api'
import type { AppUser } from '@/api/admin'
import AsyncState from '@/components/AsyncState.vue'
import CursorPager from '@/components/CursorPager.vue'
import Denied from '@/components/Denied.vue'
import PageHeader from '@/components/PageHeader.vue'
import { errorText, fieldErrors } from '@/lib/errors'
import { useFormat } from '@/lib/format'
import { useCursorPage } from '@/lib/useCursorPage'
import { useSession } from '@/stores/session'
import '@/i18n/admin'

defineOptions({ inheritAttrs: false })
const { t } = useI18n()
const fmt = useFormat()
const router = useRouter()
const session = useSession()

const status = ref<'' | AppUser['status']>('')
const list = useCursorPage((cursor) => api.admin.appUsers({ status: status.value || undefined, cursor }))
const { loading, error, reload, items, number, hasNext } = list
watch(status, list.restart)

// The value searched for stays in this component: it is sent in a request body
// and is never put into the address, the history or a message.
const by = ref<'phone' | 'email'>('phone')
const value = ref('')
const finding = ref(false)
const found = ref<AppUser | null>()
const problem = ref('')
watch([by, value], () => {
  found.value = undefined
  problem.value = ''
})

async function find() {
  const whole = value.value.trim()
  if (!whole || finding.value) return
  finding.value = true
  problem.value = ''
  try {
    found.value = await api.admin.lookupAppUser(by.value === 'phone' ? { phone: whole } : { email: whole })
  } catch (e) {
    problem.value = fieldErrors(e)[by.value] ?? errorText(e)
  } finally {
    finding.value = false
  }
}

const open = (user: AppUser) => router.push(`/platform/app-users/${encodeURIComponent(user.id)}`)
</script>

<template>
  <PageHeader :title="t('nav.app-users')" :subtitle="t('adm.users.subtitle')">
    <el-radio-group v-model="status" :aria-label="t('adm.status')">
      <el-radio-button value="">{{ t('adm.all') }}</el-radio-button>
      <el-radio-button value="active">{{ t('adm.users.statuses.active') }}</el-radio-button>
      <el-radio-button value="disabled">{{ t('adm.users.statuses.disabled') }}</el-radio-button>
    </el-radio-group>
  </PageHeader>
  <Denied v-if="!session.can('app_user.read')" />
  <div v-else class="stack">
    <section class="card">
      <div class="card-head"><h2>{{ t('adm.users.find') }}</h2></div>
      <p class="small muted">{{ t('adm.users.findNote') }}</p>
      <form class="row finder" autocomplete="off" @submit.prevent="find">
        <el-radio-group v-model="by" :aria-label="t('adm.users.findBy')">
          <el-radio-button value="phone">{{ t('adm.users.phone') }}</el-radio-button>
          <el-radio-button value="email">{{ t('adm.users.email') }}</el-radio-button>
        </el-radio-group>
        <el-input
          v-model="value" class="value" autocomplete="off" :aria-label="t('adm.users.findValue')"
          :placeholder="t(by === 'phone' ? 'adm.users.phonePlaceholder' : 'adm.users.emailPlaceholder')"
        />
        <el-button type="primary" native-type="submit" :loading="finding" :disabled="!value.trim()">{{ t('adm.users.findButton') }}</el-button>
      </form>
      <p v-if="problem" class="problem" role="alert">{{ problem }}</p>
      <p v-else-if="found === null" role="status">{{ t('adm.users.notFound') }}</p>
      <div v-else-if="found" class="row" role="status">
        <span>{{ t('adm.users.found') }}{{ t('adm.textSeparator') }}<strong>{{ found.nickname || found.id }}</strong></span>
        <span class="num muted">{{ found.phone ?? found.email }}</span>
        <el-button @click="open(found)">{{ t('adm.users.open') }}</el-button>
      </div>
    </section>

    <section class="card">
      <AsyncState :loading="loading" :error="error" :empty="!items.length" :empty-text="t('adm.users.empty')" @retry="reload">
        <el-table :data="items" @row-click="(row: unknown) => open(row as AppUser)">
          <el-table-column :label="t('adm.users.nickname')" min-width="150">
            <template #default="{ row }">
              <router-link :to="`/platform/app-users/${encodeURIComponent(row.id)}`">{{ row.nickname || row.id }}</router-link>
            </template>
          </el-table-column>
          <el-table-column :label="t('adm.users.phone')" min-width="130">
            <template #default="{ row }"><span class="num">{{ row.phone ?? '—' }}</span></template>
          </el-table-column>
          <el-table-column :label="t('adm.users.email')" min-width="170">
            <template #default="{ row }">{{ row.email ?? '—' }}</template>
          </el-table-column>
          <el-table-column :label="t('adm.users.devices')" width="90" prop="device_count" />
          <el-table-column :label="t('adm.status')" width="110">
            <template #default="{ row }">
              <el-tag :type="row.status === 'active' ? 'success' : 'info'" disable-transitions>{{ row.status ? t(`adm.users.statuses.${row.status}`) : '' }}</el-tag>
            </template>
          </el-table-column>
          <el-table-column :label="t('adm.users.lastLogin')" min-width="140">
            <template #default="{ row }">{{ fmt.relative(row.last_login_at) }}</template>
          </el-table-column>
        </el-table>
        <CursorPager :number="number" :has-next="hasNext" @previous="list.previous" @next="list.next" />
      </AsyncState>
    </section>
  </div>
</template>

<style scoped>
.finder {
  flex-wrap: wrap;
}
.value {
  width: 340px;
}
.problem {
  color: var(--c-alert-text);
}
</style>
