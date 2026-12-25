<script setup lang="ts">
import type { FormInstance, FormRules } from 'element-plus'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ThingModel, ThingProperty, ValueType } from '@/api/types'
import { confirmDanger } from '@/lib/actions'

const props = defineProps<{ model: ThingModel }>()
const emit = defineEmits<{ save: [model: ThingModel] }>()
const { t } = useI18n()

const view = ref<'table' | 'json'>('table')
const types: ValueType[] = ['bool', 'int', 'float', 'string', 'enum', 'json']
const form = ref<FormInstance>()
/** Index of the property being edited, -1 for a new one, null when closed. */
const editing = ref<number | null>(null)
const draft = reactive<{ id: string; name: string; type: ValueType; access: 'r' | 'rw'; unit: string; min: string; max: string }>(
  { id: '', name: '', type: 'int', access: 'r', unit: '', min: '', max: '' },
)
const number = (v: string) => (v.trim() === '' ? undefined : Number(v))
const rules = computed<FormRules>(() => ({
  id: [
    { required: true, message: t('model.idRequired'), trigger: 'blur' },
    { pattern: /^[a-z][a-z0-9_]*$/, message: t('model.idPattern'), trigger: 'blur' },
    {
      validator: (_r, value: string, done) =>
        done(props.model.properties.some((p, i) => p.id === value && i !== editing.value) ? new Error(t('model.idTaken')) : undefined),
      trigger: 'blur',
    },
  ],
  name: [{ required: true, message: t('model.nameRequired'), trigger: 'blur' }],
  max: [
    {
      validator: (_r, _v, done) => {
        const [min, max] = [number(draft.min), number(draft.max)]
        if (Number.isNaN(min) || Number.isNaN(max)) return done(new Error(t('model.notNumber')))
        done(min !== undefined && max !== undefined && min >= max ? new Error(t('model.minMax')) : undefined)
      },
      trigger: 'blur',
    },
  ],
}))

function edit(index: number) {
  const p = props.model.properties[index]
  Object.assign(draft, {
    id: p?.id ?? '', name: p?.name ?? '', type: p?.type ?? 'int', access: p?.access ?? 'r', unit: p?.unit ?? '',
    min: p?.min?.toString() ?? '', max: p?.max?.toString() ?? '',
  })
  editing.value = index
}

async function apply() {
  if (!(await form.value?.validate().catch(() => false))) return
  const property: ThingProperty = { id: draft.id, name: draft.name, type: draft.type, access: draft.access }
  if (draft.unit) property.unit = draft.unit
  if (draft.type === 'int' || draft.type === 'float') {
    property.min = number(draft.min)
    property.max = number(draft.max)
  }
  const properties = [...props.model.properties]
  if (editing.value === -1) properties.push(property)
  else properties[editing.value!] = property
  editing.value = null
  emit('save', { ...props.model, properties })
}

async function remove(p: ThingProperty) {
  if (!(await confirmDanger(t('model.confirmDelete', { name: p.name }), t('common.delete')))) return
  emit('save', { ...props.model, properties: props.model.properties.filter((x) => x.id !== p.id) })
}
</script>

<template>
  <div class="stack">
    <div class="row">
      <el-radio-group v-model="view" :aria-label="t('model.view')">
        <el-radio-button value="table">{{ t('model.table') }}</el-radio-button>
        <el-radio-button value="json">JSON</el-radio-button>
      </el-radio-group>
    </div>

    <pre v-if="view === 'json'" class="card mono">{{ JSON.stringify(model, null, 2) }}</pre>

    <template v-else>
      <section class="card">
        <div class="card-head">
          <h2>{{ t('model.properties') }}</h2>
          <el-button @click="edit(-1)">{{ t('model.addProperty') }}</el-button>
        </div>
        <el-table :data="model.properties" :empty-text="t('model.none')">
          <el-table-column :label="t('model.id')" min-width="140"><template #default="{ row }"><span class="mono">{{ row.id }}</span></template></el-table-column>
          <el-table-column :label="t('model.name')" prop="name" min-width="160" />
          <el-table-column :label="t('model.type')" min-width="90"><template #default="{ row }">{{ t(`valueType.${row.type}`) }}</template></el-table-column>
          <el-table-column :label="t('model.unit')" prop="unit" width="80" />
          <el-table-column :label="t('model.range')" width="120">
            <template #default="{ row }"><span class="num">{{ row.min !== undefined || row.max !== undefined ? `${row.min ?? '…'} – ${row.max ?? '…'}` : '' }}</span></template>
          </el-table-column>
          <el-table-column :label="t('model.access')" width="110"><template #default="{ row }">{{ t(`access.${row.access}`) }}</template></el-table-column>
          <el-table-column width="140" align="right">
            <template #default="{ row, $index }">
              <el-button link type="primary" @click="edit($index)">{{ t('common.edit') }}</el-button>
              <el-button link type="danger" @click="remove(row as ThingProperty)">{{ t('common.delete') }}</el-button>
            </template>
          </el-table-column>
        </el-table>
      </section>
      <div class="grid grid-2">
        <section class="card">
          <div class="card-head"><h2>{{ t('model.events') }}</h2></div>
          <el-table :data="model.events" :empty-text="t('model.none')">
            <el-table-column :label="t('model.id')"><template #default="{ row }"><span class="mono">{{ row.id }}</span></template></el-table-column>
            <el-table-column :label="t('model.name')" prop="name" />
          </el-table>
        </section>
        <section class="card">
          <div class="card-head"><h2>{{ t('model.services') }}</h2></div>
          <el-table :data="model.services" :empty-text="t('model.none')">
            <el-table-column :label="t('model.id')" min-width="170"><template #default="{ row }"><span class="mono wrap-any">{{ row.id }}</span></template></el-table-column>
            <el-table-column :label="t('model.name')" prop="name" min-width="110" />
            <el-table-column :label="t('model.source')" min-width="90">
              <template #default="{ row }">{{ t(`model.from.${row.source ?? 'model'}`) }}</template>
            </el-table-column>
          </el-table>
        </section>
      </div>
    </template>

    <el-dialog :model-value="editing !== null" :title="t(editing === -1 ? 'model.addProperty' : 'model.editProperty')" width="480" @close="editing = null">
      <el-form ref="form" :key="editing ?? 'closed'" :model="draft" :rules="rules" label-position="top">
        <el-form-item :label="t('model.id')" prop="id"><el-input v-model="draft.id" /></el-form-item>
        <el-form-item :label="t('model.name')" prop="name"><el-input v-model="draft.name" /></el-form-item>
        <div class="grid grid-pair">
          <el-form-item :label="t('model.type')">
            <el-select v-model="draft.type"><el-option v-for="v in types" :key="v" :value="v" :label="t(`valueType.${v}`)" /></el-select>
          </el-form-item>
          <el-form-item :label="t('model.access')">
            <el-select v-model="draft.access"><el-option v-for="v in ['r', 'rw']" :key="v" :value="v" :label="t(`access.${v}`)" /></el-select>
          </el-form-item>
        </div>
        <el-form-item :label="t('model.unit')"><el-input v-model="draft.unit" /></el-form-item>
        <div v-if="draft.type === 'int' || draft.type === 'float'" class="grid grid-pair">
          <el-form-item :label="t('model.min')"><el-input v-model="draft.min" /></el-form-item>
          <el-form-item :label="t('model.max')" prop="max"><el-input v-model="draft.max" /></el-form-item>
        </div>
      </el-form>
      <template #footer>
        <el-button @click="editing = null">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" @click="apply">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<style scoped>
pre {
  overflow: auto;
  margin: 0;
  color: var(--c-ink);
}
.grid-pair {
  grid-template-columns: 1fr 1fr;
}
</style>
