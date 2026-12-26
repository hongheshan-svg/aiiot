<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { api } from '@/api'
import type { TenantRecord } from '@/api/admin'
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

const list = useCursorPage((cursor) => api.admin.tenantRecords({ cursor }))
const { loading, error, reload, items, number, hasNext } = list

async function toggle(tenant: TenantRecord) {
  const suspend = tenant.status === 'active'
  if (!(await confirmDanger(t(suspend ? 'adm.tenants.confirmSuspend' : 'adm.tenants.confirmResume', { name: tenant.name }), t(suspend ? 'adm.tenants.suspend' : 'adm.tenants.resume')))) return
  if (await act(() => api.admin.setTenantStatus(tenant.id, suspend ? 'suspended' : 'active'), t('common.saved'))) {
    await session.refresh()
    await reload()
  }
}

async function allowPlatform(tenant: TenantRecord) {
  const allow = !tenant.platform_services
  if (!(await confirmDanger(t(allow ? 'adm.tenants.confirmPlatformOn' : 'adm.tenants.confirmPlatformOff', { name: tenant.name }), t('common.confirm')))) return
  if (await act(() => api.admin.setPlatformServices(tenant.id, allow), t('common.saved'))) {
    await session.refresh()
    await reload()
  }
}

const blank = () => ({ name: '', slug: '', brand_name: '', app_key: '', timezone: '', locale: '' })
const form = reactive(blank())
const open = ref(false)
const errors = ref<Record<string, string>>({})
const problem = ref('')
watch(open, () => {
  Object.assign(form, blank())
  errors.value = {}
  problem.value = ''
})
async function create() {
  errors.value = {}
  problem.value = ''
  if (!form.name || !form.slug) return void (problem.value = t('adm.tenants.required'))
  try {
    const given = Object.fromEntries(Object.entries(form).filter(([, v]) => v)) as { name: string; slug: string }
    await api.admin.createTenant(given)
    ElMessage.success(t('adm.tenants.created'))
    open.value = false
    await session.refresh()
    await reload()
  } catch (e) {
    errors.value = fieldErrors(e)
    problem.value = errorText(e)
  }
}
</script>

<template>
  <PageHeader :title="t('nav.tenants')" :subtitle="t('adm.tenants.subtitle')">
    <el-button v-if="session.can('tenant.manage')" type="primary" @click="open = true">{{ t('adm.tenants.add') }}</el-button>
  </PageHeader>
  <Denied v-if="!session.can('tenant.read')" />
  <section v-else class="card">
    <AsyncState :loading="loading" :error="error" :empty="!items.length" :empty-text="t('adm.tenants.empty')" @retry="reload">
      <el-table :data="items">
        <el-table-column :label="t('adm.tenants.name')" min-width="180" prop="name" />
        <el-table-column :label="t('adm.tenants.slug')" min-width="130" prop="slug" />
        <el-table-column :label="t('adm.tenants.timezone')" min-width="150" prop="timezone" />
        <el-table-column :label="t('adm.tenants.locale')" min-width="110" prop="default_locale" />
        <el-table-column :label="t('adm.created')" min-width="170">
          <template #default="{ row }">{{ fmt.dateTime(row.created_at) }}</template>
        </el-table-column>
        <el-table-column :label="t('adm.status')" width="120">
          <template #default="{ row }">
            <el-tag :type="row.status === 'active' ? 'success' : 'danger'" disable-transitions>{{ row.status ? t(`adm.tenants.statuses.${row.status}`) : '' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('adm.tenants.platformServices')" width="140">
          <template #default="{ row }">
            <el-switch
              :model-value="row.platform_services" :disabled="!session.can('tenant.manage')"
              :aria-label="`${t('adm.tenants.platformServices')} · ${row.name}`" @click="session.can('tenant.manage') && allowPlatform(row as TenantRecord)"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="session.can('tenant.manage')" width="110" align="right">
          <template #default="{ row }">
            <el-button size="small" @click="toggle(row as TenantRecord)">{{ t(row.status === 'active' ? 'adm.tenants.suspend' : 'adm.tenants.resume') }}</el-button>
          </template>
        </el-table-column>
      </el-table>
      <CursorPager :number="number" :has-next="hasNext" @previous="list.previous" @next="list.next" />
    </AsyncState>
  </section>

  <el-dialog v-model="open" :title="t('adm.tenants.add')" width="480">
    <el-form label-position="top" @submit.prevent="create">
      <el-alert v-if="problem" type="error" :title="problem" :closable="false" show-icon />
      <el-form-item :label="t('adm.tenants.name')" :error="errors.name"><el-input v-model="form.name" /></el-form-item>
      <el-form-item :label="t('adm.tenants.slug')" :error="errors.slug">
        <el-input v-model="form.slug" />
        <span class="small muted">{{ t('adm.tenants.slugHint') }}</span>
      </el-form-item>
      <el-form-item :label="t('adm.tenants.brandName')" :error="errors.brand_name"><el-input v-model="form.brand_name" /></el-form-item>
      <el-form-item :label="t('adm.tenants.appKey')" :error="errors.app_key"><el-input v-model="form.app_key" /></el-form-item>
      <el-form-item :label="t('adm.tenants.timezone')" :error="errors.timezone"><el-input v-model="form.timezone" placeholder="Asia/Shanghai" /></el-form-item>
      <el-form-item :label="t('adm.tenants.locale')" :error="errors.locale"><el-input v-model="form.locale" placeholder="zh-CN" /></el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="open = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" @click="create">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>
