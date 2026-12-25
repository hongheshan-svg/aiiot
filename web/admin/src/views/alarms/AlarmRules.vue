<script setup lang="ts">
import { computed, reactive, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { AlarmLevel, AlarmRule, Comparison, Device } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import { act, confirmDanger } from '@/lib/actions'
import { alarmTone } from '@/lib/alarms'
import { errorDetails, fieldErrors } from '@/lib/errors'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import type { Line } from '@/workspaces/types'

const props = defineProps<{ line: Line }>()
const { t } = useI18n()
const session = useSession()
const manage = computed(() => session.can('alarm.manage'))

const { data, loading, error, reload } = useAsync(async () => {
  const [rules, products] = await Promise.all([api.alarms.rules(props.line.categories), api.products.list()])
  return { rules, products: products.filter((p) => props.line.categories.includes(p.category)) }
})

const numeric = (id: string) => data.value?.products.find((p) => p.id === id)?.thing_model.properties.filter((p) => ['int', 'float', 'bool'].includes(p.type)) ?? []
const productName = (id: string) => data.value?.products.find((p) => p.id === id)?.name ?? id
const propertyName = (rule: AlarmRule) => numeric(rule.product_id).find((p) => p.id === rule.property)?.name ?? rule.property

const open = ref(false)
const editing = ref<string | null>(null)
const saving = ref(false)
const problem = ref('')
const refused = ref<Record<string, string>>({})
const devices = shallowRef<Device[]>([])
const form = reactive({
  product_id: '', device_id: '', property: '', comparison: '>' as Comparison,
  threshold: undefined as number | undefined, clear_threshold: undefined as number | undefined, severity: 'warning' as AlarmLevel, enabled: true,
})

async function pickDevices() {
  devices.value = []
  if (!form.product_id) return
  await act(async () => (devices.value = (await api.devices.list({ product_id: form.product_id, limit: 100 })).items))
}

function productChanged() {
  form.device_id = ''
  form.property = ''
  void pickDevices()
}

function start(rule?: AlarmRule) {
  editing.value = rule?.id ?? null
  problem.value = ''
  refused.value = {}
  Object.assign(form, {
    product_id: rule?.product_id ?? '', device_id: rule?.device_id ?? '', property: rule?.property ?? '', comparison: rule?.comparison ?? '>',
    threshold: rule?.threshold, clear_threshold: rule?.clear_threshold, severity: rule?.severity ?? 'warning', enabled: rule?.enabled ?? true,
  })
  void pickDevices()
  open.value = true
}

async function save() {
  problem.value = ''
  refused.value = {}
  if (!form.product_id || !form.property || form.threshold === undefined) {
    problem.value = t('alarms.need')
    return
  }
  saving.value = true
  const input = {
    ...form, threshold: form.threshold, device_id: form.device_id || null, clear_threshold: form.clear_threshold ?? null,
  }
  try {
    if (editing.value) await api.alarms.updateRule(editing.value, input)
    else await api.alarms.createRule(input)
    open.value = false
    await reload()
  } catch (e) {
    refused.value = fieldErrors(e)
    problem.value = errorDetails(e)
  } finally {
    saving.value = false
  }
}

async function remove(rule: AlarmRule) {
  if (!(await confirmDanger(t('alarms.confirmDelete'), t('common.delete')))) return
  if (await act(() => api.alarms.removeRule(rule.id))) await reload()
}
</script>

<template>
  <section class="card">
    <div class="card-head">
      <h2>{{ t('alarms.rules') }}</h2>
      <el-button v-if="manage" round :disabled="!data?.products.length" @click="start()">{{ t('alarms.addRule') }}</el-button>
    </div>
    <AsyncState :loading="loading && !data" :error="error" :empty="!data?.rules.length" :empty-text="t('alarms.noRules')" @retry="reload">
      <el-table :data="data?.rules">
        <el-table-column :label="t('alarms.product')" min-width="160"><template #default="{ row }">{{ productName(row.product_id) }}</template></el-table-column>
        <el-table-column :label="t('alarms.condition')" min-width="220">
          <template #default="{ row }">{{ propertyName(row as AlarmRule) }} <span class="mono">{{ row.comparison }} {{ row.threshold }}</span></template>
        </el-table-column>
        <el-table-column :label="t('alarms.clear')" width="110" prop="clear_threshold" />
        <el-table-column :label="t('alarms.level')" width="100">
          <template #default="{ row }"><el-tag :type="alarmTone[row.severity as AlarmLevel]" disable-transitions>{{ t(`alarm.${row.severity}`) }}</el-tag></template>
        </el-table-column>
        <el-table-column :label="t('alarms.enabled')" width="90"><template #default="{ row }">{{ row.enabled ? t('common.on') : t('common.off') }}</template></el-table-column>
        <el-table-column v-if="manage" min-width="130" align="right">
          <template #default="{ row }">
            <el-button link type="primary" @click="start(row as AlarmRule)">{{ t('common.edit') }}</el-button>
            <el-button link type="danger" @click="remove(row as AlarmRule)">{{ t('common.delete') }}</el-button>
          </template>
        </el-table-column>
      </el-table>
    </AsyncState>

    <el-dialog v-model="open" :title="t(editing ? 'alarms.editRule' : 'alarms.addRule')" width="min(520px, 92vw)">
      <el-form label-position="top" @submit.prevent="save">
        <el-form-item :label="t('alarms.product')" :error="refused.product_id">
          <el-select v-model="form.product_id" :disabled="!!editing" :aria-label="t('alarms.product')" @change="productChanged">
            <el-option v-for="p in data?.products ?? []" :key="p.id" :value="p.id" :label="p.name" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('alarms.device')" :error="refused.device_id">
          <el-select v-model="form.device_id" :disabled="!!editing" :aria-label="t('alarms.device')">
            <el-option value="" :label="t('alarms.anyDevice')" />
            <el-option v-for="d in devices" :key="d.id" :value="d.id" :label="d.name" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('alarms.property')" :error="refused.property">
          <el-select v-model="form.property" :disabled="!!editing" :aria-label="t('alarms.property')">
            <el-option v-for="p in numeric(form.product_id)" :key="p.id" :value="p.id" :label="p.name" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('alarms.condition')" :error="refused.comparison || refused.threshold">
          <div class="row condition">
            <el-select v-model="form.comparison" class="comparison" :aria-label="t('alarms.condition')">
              <el-option v-for="c in ['>', '>=', '<', '<=']" :key="c" :value="c" :label="c" />
            </el-select>
            <el-input-number v-model="form.threshold" :controls="false" :aria-label="t('alarms.threshold')" />
          </div>
        </el-form-item>
        <el-form-item :label="t('alarms.clear')" :error="refused.clear_threshold">
          <el-input-number v-model="form.clear_threshold" :controls="false" :placeholder="t('alarms.clearHint')" :aria-label="t('alarms.clear')" />
        </el-form-item>
        <el-form-item :label="t('alarms.level')" :error="refused.severity">
          <el-radio-group v-model="form.severity">
            <el-radio-button v-for="s in ['critical', 'warning', 'info']" :key="s" :value="s">{{ t(`alarm.${s}`) }}</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="t('alarms.enabled')"><el-switch v-model="form.enabled" :aria-label="t('alarms.enabled')" /></el-form-item>
      </el-form>
      <el-alert v-if="problem" type="error" :closable="false" :title="problem" class="multiline" />
      <template #footer>
        <el-button @click="open = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="save">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.condition {
  gap: var(--s-s);
  width: 100%;
}
.comparison {
  width: 90px;
}
</style>
