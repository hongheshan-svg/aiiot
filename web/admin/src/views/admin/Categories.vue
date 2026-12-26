<script setup lang="ts">
// The tenant's own categories of hardware: what products of them are called,
// and the icon and colour they start with in the app.
import { ElMessage } from 'element-plus'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { OwnCategory } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import Denied from '@/components/Denied.vue'
import IconPicker from '@/components/IconPicker.vue'
import PageHeader from '@/components/PageHeader.vue'
import { act, confirmDanger } from '@/lib/actions'
import { errorText, fieldErrors } from '@/lib/errors'
import { pickText, tagOf, withText } from '@/lib/localized'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import '@/i18n/admin'

const { t, locale } = useI18n()
const session = useSession()
const manage = computed(() => session.can('product.manage'))
const { data, loading, error, reload } = useAsync(() => api.categories.list())

const open = ref(false)
const editing = ref<OwnCategory>()
const form = reactive({ key: '', zh: '', en: '', icon: '', color: '' })
const errors = ref<Record<string, string>>({})
const problem = ref('')
const busy = ref(false)

function edit(category?: OwnCategory) {
  editing.value = category
  const word = (tag: string) => category?.names[tagOf(category.names, tag) ?? ''] ?? ''
  Object.assign(form, { key: category?.key ?? '', zh: word('zh-CN'), en: word('en'), icon: category?.icon ?? '', color: category?.color ?? '' })
  errors.value = {}
  problem.value = ''
  open.value = true
}

async function save() {
  errors.value = {}
  problem.value = ''
  const names = withText(withText(editing.value?.names, 'zh-CN', form.zh.trim()), 'en', form.en.trim())
  if (!editing.value && !form.key.trim()) errors.value.key = t('errors.field.required')
  if (!names) problem.value = t('adm.cat.needName')
  if (Object.keys(errors.value).length || !names) return
  busy.value = true
  const input = { names, icon: form.icon.trim(), color: form.color ?? '' }
  try {
    if (editing.value) await api.categories.update(editing.value.id, input)
    else await api.categories.create({ key: form.key.trim(), ...input })
    ElMessage.success(t('common.saved'))
    open.value = false
    // Menus and product forms name categories too.
    await Promise.all([reload(), session.refresh()])
  } catch (e) {
    errors.value = fieldErrors(e)
    problem.value = errorText(e)
  }
  busy.value = false
}

async function remove(category: OwnCategory) {
  if (!(await confirmDanger(t('adm.cat.confirmDelete', { name: pickText(category.names, locale.value) }), t('common.delete')))) return
  if (await act(() => api.categories.remove(category.id), t('adm.cat.deleted'))) await reload()
}
</script>

<template>
  <PageHeader :title="t('nav.categories')" :subtitle="t('adm.cat.subtitle')">
    <el-button v-if="manage" type="primary" @click="edit()">{{ t('adm.cat.add') }}</el-button>
  </PageHeader>
  <Denied v-if="!session.can('product.read')" />
  <section v-else class="card">
    <AsyncState :loading="loading" :error="error" :empty="!data?.length" :empty-text="t('adm.cat.empty')" @retry="reload">
      <el-table :data="data" row-key="id">
        <el-table-column :label="t('adm.cat.name')" min-width="180">
          <template #default="{ row }">
            <span class="row">
              <span class="dot" :style="{ background: row.color || 'var(--c-primary)' }" aria-hidden="true" />
              {{ pickText(row.names, locale) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column :label="t('adm.cat.key')" min-width="140">
          <template #default="{ row }"><span class="mono">{{ row.key }}</span></template>
        </el-table-column>
        <el-table-column :label="t('adm.cat.names')" min-width="220">
          <template #default="{ row }">
            <span v-for="(value, tag) in row.names" :key="tag" class="name"><span class="tiny muted">{{ tag }}</span> {{ value }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('adm.cat.icon')" min-width="110">
          <template #default="{ row }"><span class="mono">{{ row.icon || '—' }}</span></template>
        </el-table-column>
        <el-table-column :label="t('adm.cat.color')" min-width="100">
          <template #default="{ row }"><span class="mono">{{ row.color || '—' }}</span></template>
        </el-table-column>
        <el-table-column v-if="manage" min-width="160" align="right">
          <template #default="{ row }">
            <el-button size="small" @click="edit(row as OwnCategory)">{{ t('common.edit') }}</el-button>
            <el-button size="small" type="danger" plain @click="remove(row as OwnCategory)">{{ t('common.delete') }}</el-button>
          </template>
        </el-table-column>
      </el-table>
    </AsyncState>
  </section>

  <el-dialog v-model="open" :title="t(editing ? 'adm.cat.edit' : 'adm.cat.add')" width="min(560px, 92vw)">
    <el-form label-position="top" @submit.prevent="save">
      <el-alert v-if="problem" type="error" :title="problem" :closable="false" show-icon />
      <el-form-item :label="t('adm.cat.key')" :error="errors.key">
        <el-input v-model="form.key" maxlength="32" :disabled="!!editing" :aria-label="t('adm.cat.key')" />
        <span class="small muted">{{ t('adm.cat.keyHint') }}</span>
      </el-form-item>
      <el-form-item :label="t('adm.cat.nameZh')" :error="errors.names"><el-input v-model="form.zh" maxlength="100" :aria-label="t('adm.cat.nameZh')" /></el-form-item>
      <el-form-item :label="t('adm.cat.nameEn')"><el-input v-model="form.en" maxlength="100" :aria-label="t('adm.cat.nameEn')" /></el-form-item>
      <el-form-item :label="t('adm.cat.icon')" :error="errors.icon"><IconPicker v-model="form.icon" :label="t('adm.cat.icon')" /></el-form-item>
      <el-form-item :label="t('adm.cat.color')" :error="errors.color">
        <span class="row">
          <el-color-picker v-model="form.color" :aria-label="t('adm.cat.color')" />
          <el-input v-model="form.color" class="hex" maxlength="7" placeholder="#RRGGBB" :aria-label="t('adm.cat.color')" />
        </span>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="open = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="busy" @click="save">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.dot {
  width: 12px;
  height: 12px;
  border-radius: 50%;
}
.name {
  display: inline-block;
  margin-right: var(--s-m);
}
.hex {
  width: 130px;
}
</style>
