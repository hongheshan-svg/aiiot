<script setup lang="ts">
// Edits the thing model (what the hardware has) and, beside it, the
// presentation settings (how the console shows it).
import type { FormInstance, FormRules } from 'element-plus'
import { computed, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Presentation, PropertyHint, ThingModel, ThingProperty, ThingService, ValueType, Widget } from '@/api/types'
import { shownProperties, widgetsFor } from '@/derive/model'
import { confirmDanger } from '@/lib/actions'
import { editedProperty, type PropertyDraft } from '@/lib/thingModel'
import '@/i18n/admin'

const props = defineProps<{ model: ThingModel; presentation: Presentation; readonly?: boolean }>()
// A new model and the settings that go with it are one change, saved as one.
const emit = defineEmits<{ save: [model: ThingModel, presentation?: Presentation]; present: [presentation: Presentation] }>()
const { t } = useI18n()

const view = ref<'table' | 'json'>('table')
const types: ValueType[] = ['bool', 'int', 'float', 'string', 'enum', 'json']
const shown = computed(() => shownProperties(props.model, props.presentation))

/** Writes out every property's settings, so that changing one keeps the rest. */
function present(id: string, patch: PropertyHint) {
  const all = Object.fromEntries(shown.value.map((p) => [p.id, { key: p.key, list: p.list, widget: p.widget, aggregate: p.aggregate }]))
  emit('present', { ...all, [id]: { ...all[id], ...patch } })
}

const form = ref<FormInstance>()
/** Index of the property being edited, -1 for a new one, null when closed. */
const editing = ref<number | null>(null)
const draft = reactive<PropertyDraft & { key: boolean; list: boolean }>({
  id: '', name: '', type: 'int', access: 'r', unit: '', min: '', max: '', options: '', readService: '', readPath: '', writeService: '', writeArgument: '', key: true, list: true,
})
const number = (v: string) => (v.trim() === '' ? undefined : Number(v))
const idRules = (taken: (value: string) => boolean) => [
  { required: true, message: t('model.idRequired'), trigger: 'blur' },
  { pattern: /^[a-z][a-z0-9_]*$/, message: t('model.idPattern'), trigger: 'blur' },
  { validator: (_r: unknown, value: string, done: (e?: Error) => void) => done(taken(value) ? new Error(t('model.idTaken')) : undefined), trigger: 'blur' },
]
const rules = computed<FormRules>(() => ({
  id: idRules((value) => props.model.properties.some((p, i) => p.id === value && i !== editing.value)),
  name: [{ required: true, message: t('model.nameRequired'), trigger: 'blur' }],
  readPath: [{ validator: (_r, value: string, done) => done(value && !value.startsWith('/') ? new Error(t('adm.model.pathError')) : undefined), trigger: 'blur' }],
  writeArgument: [
    { validator: (_r, value: string, done) => done(draft.writeService.trim() && draft.access === 'rw' && !value.trim() ? new Error(t('adm.model.argumentRequired')) : undefined), trigger: 'blur' },
  ],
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
  const hint = shown.value[index]
  Object.assign(draft, {
    id: p?.id ?? '', name: p?.name ?? '', type: p?.type ?? 'int', access: p?.access ?? 'r', unit: p?.unit ?? '',
    min: p?.min?.toString() ?? '', max: p?.max?.toString() ?? '', options: p?.options?.map((o) => o.value).join(', ') ?? '',
    readService: p?.read?.service ?? '', readPath: p?.read?.path ?? '', writeService: p?.write?.service ?? '', writeArgument: p?.write?.argument ?? '',
    key: hint?.key ?? true, list: hint?.list ?? true,
  })
  editing.value = index
}

async function apply() {
  if (!(await form.value?.validate().catch(() => false))) return
  const property = editedProperty(editing.value === -1 ? undefined : props.model.properties[editing.value!], draft)
  const properties = [...props.model.properties]
  const index = editing.value!
  if (index === -1) properties.push(property)
  else properties[index] = property
  const settings = Object.fromEntries(shown.value.map((p) => [p.id, { key: p.key, list: p.list, widget: p.widget, aggregate: p.aggregate }]))
  editing.value = null
  emit('save', { ...props.model, properties }, { ...settings, [property.id]: { ...settings[property.id], key: draft.key, list: draft.list } })
}

async function remove(p: ThingProperty) {
  if (!(await confirmDanger(t('model.confirmDelete', { name: p.name }), t('common.delete')))) return
  emit('save', { ...props.model, properties: props.model.properties.filter((x) => x.id !== p.id) })
}

const serviceForm = ref<FormInstance>()
const adding = ref(false)
const service = reactive({ kind: 'declared' as 'declared' | 'tool', id: '', name: '', argument: false, hidden: false, user_only: false })
const taken = (value: string) => props.model.services.some((s) => s.id === value)
const serviceRules = computed<FormRules>(() => ({
  // A device names its tools itself, dots and all.
  id:
    service.kind === 'declared'
      ? idRules(taken)
      : [
          { required: true, message: t('model.idRequired'), trigger: 'blur' },
          { pattern: /^\S{1,128}$/, message: t('adm.model.toolIdPattern'), trigger: 'blur' },
          { validator: (_r: unknown, value: string, done: (e?: Error) => void) => done(taken(value) ? new Error(t('model.idTaken')) : undefined), trigger: 'blur' },
        ],
  name: [{ required: true, message: t('model.nameRequired'), trigger: 'blur' }],
}))
function newService() {
  Object.assign(service, { kind: 'declared', id: '', name: '', argument: false, hidden: false, user_only: false })
  adding.value = true
}
async function addService() {
  if (!(await serviceForm.value?.validate().catch(() => false))) return
  const next: ThingService = { id: service.id, name: service.name, source: service.kind === 'tool' ? 'mcp' : 'model' }
  if (service.argument && service.kind === 'declared') next.input_schema = { type: 'object' }
  if (service.hidden) next.hidden = true
  if (service.user_only) next.user_only = true
  adding.value = false
  emit('save', { ...props.model, services: [...props.model.services, next] })
}
function mark(id: string, member: 'hidden' | 'user_only', on: boolean) {
  const services = props.model.services.map((s) => {
    if (s.id !== id) return s
    const next = { ...s, [member]: on }
    if (!on) delete next[member]
    return next
  })
  emit('save', { ...props.model, services })
}
async function removeService(s: ThingService) {
  if (!(await confirmDanger(t('model.confirmDeleteService', { name: s.name }), t('common.delete')))) return
  emit('save', { ...props.model, services: props.model.services.filter((x) => x.id !== s.id) })
}

const range = (p: ThingProperty) => (p.min !== undefined || p.max !== undefined ? ` ${p.min ?? '…'}–${p.max ?? '…'}` : '')
</script>

<template>
  <div class="stack">
    <div class="row">
      <el-radio-group v-model="view" :aria-label="t('model.view')">
        <el-radio-button value="table">{{ t('model.table') }}</el-radio-button>
        <el-radio-button value="json">JSON</el-radio-button>
      </el-radio-group>
    </div>

    <pre v-if="view === 'json'" class="card mono">{{ JSON.stringify({ thing_model: model, presentation }, null, 2) }}</pre>

    <template v-else>
      <section class="card">
        <div class="card-head">
          <h2>{{ t('model.properties') }}</h2>
          <el-button v-if="!readonly" type="primary" @click="edit(-1)">{{ t('model.addProperty') }}</el-button>
        </div>
        <p class="small muted note">{{ t('model.presentationNote') }}</p>
        <el-table :data="shown" :empty-text="t('model.none')">
          <el-table-column :label="t('model.name')" min-width="150">
            <template #default="{ row }">
              <div class="ink">{{ row.name }}</div>
              <div class="tiny muted"><span class="mono">{{ row.id }}</span> · {{ t(`valueType.${row.type}`) }}{{ range(row as ThingProperty) }} {{ row.unit }} · {{ t(`access.${row.access}`) }}</div>
              <div v-if="row.read" class="tiny muted wrap-any">{{ t('adm.model.readsFrom', { service: `${row.read.service}${row.read.path ? ` ${row.read.path}` : ''}` }) }}</div>
              <div v-if="row.write" class="tiny muted wrap-any">{{ t('adm.model.writesTo', { service: `${row.write.service} (${row.write.argument})` }) }}</div>
            </template>
          </el-table-column>
          <el-table-column :label="t('model.widget')" min-width="112">
            <template #default="{ row }">
              <el-select :model-value="row.widget" :disabled="readonly" size="small" :aria-label="`${t('model.widget')}: ${row.name}`" @change="(v: Widget) => present(row.id, { widget: v })">
                <el-option v-for="w in widgetsFor(row as ThingProperty)" :key="w" :value="w" :label="t(`model.widgets.${w}`)" />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column :label="t('model.key')" width="62" align="center">
            <template #default="{ row }"><el-checkbox :model-value="row.key" :disabled="readonly" :aria-label="`${t('model.key')}: ${row.name}`" @change="(v: unknown) => present(row.id, { key: !!v })" /></template>
          </el-table-column>
          <el-table-column :label="t('model.inList')" width="62" align="center">
            <template #default="{ row }"><el-checkbox :model-value="row.list" :disabled="readonly" :aria-label="`${t('model.inList')}: ${row.name}`" @change="(v: unknown) => present(row.id, { list: !!v })" /></template>
          </el-table-column>
          <el-table-column v-if="!readonly" width="96" align="right">
            <template #default="{ row, $index }">
              <el-button link type="primary" @click="edit($index)">{{ t('common.edit') }}</el-button>
              <el-button link type="danger" @click="remove(row as ThingProperty)">{{ t('common.delete') }}</el-button>
            </template>
          </el-table-column>
        </el-table>
      </section>
      <section class="card">
        <div class="card-head">
          <h2>{{ t('model.services') }}</h2>
          <el-button v-if="!readonly" @click="newService">{{ t('model.addService') }}</el-button>
        </div>
        <p class="small muted note">{{ t('adm.model.hiddenHelp') }}</p>
        <el-table :data="model.services" :empty-text="t('model.none')">
          <el-table-column :label="t('model.name')" min-width="160">
            <template #default="{ row }"><div class="ink">{{ row.name }}</div><div class="tiny muted mono wrap-any">{{ row.id }}</div></template>
          </el-table-column>
          <el-table-column :label="t('model.source')" min-width="90">
            <template #default="{ row }">{{ t(`model.from.${row.source ?? 'model'}`) }}</template>
          </el-table-column>
          <el-table-column :label="t('adm.model.hidden')" width="90" align="center">
            <template #default="{ row }"><el-checkbox :model-value="!!row.hidden" :disabled="readonly" :aria-label="`${t('adm.model.hidden')}: ${row.name}`" @change="(v: unknown) => mark(row.id, 'hidden', !!v)" /></template>
          </el-table-column>
          <el-table-column :label="t('adm.model.userOnly')" width="90" align="center">
            <template #default="{ row }"><el-checkbox :model-value="!!row.user_only" :disabled="readonly" :aria-label="`${t('adm.model.userOnly')}: ${row.name}`" @change="(v: unknown) => mark(row.id, 'user_only', !!v)" /></template>
          </el-table-column>
          <el-table-column width="80" align="right">
            <template #default="{ row }">
              <el-button v-if="!readonly" link type="danger" @click="removeService(row as ThingService)">{{ t('common.delete') }}</el-button>
            </template>
          </el-table-column>
        </el-table>
      </section>
      <section v-if="model.events.length" class="card">
        <div class="card-head"><h2>{{ t('model.events') }}</h2></div>
        <el-table :data="model.events">
          <el-table-column :label="t('model.id')"><template #default="{ row }"><span class="mono">{{ row.id }}</span></template></el-table-column>
          <el-table-column :label="t('model.name')" prop="name" />
        </el-table>
      </section>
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
        <el-form-item v-if="draft.type === 'enum'" :label="t('model.options')"><el-input v-model="draft.options" /></el-form-item>
        <fieldset class="mapping">
          <legend>{{ t('adm.model.mapping') }}</legend>
          <p class="small muted">{{ t('adm.model.mappingNote') }}</p>
          <el-form-item :label="t('adm.model.readService')" prop="readService"><el-input v-model="draft.readService" /></el-form-item>
          <el-form-item :label="t('adm.model.readPath')" prop="readPath"><el-input v-model="draft.readPath" /></el-form-item>
          <template v-if="draft.access === 'rw'">
            <el-form-item :label="t('adm.model.writeService')" prop="writeService"><el-input v-model="draft.writeService" /></el-form-item>
            <el-form-item :label="t('adm.model.writeArgument')" prop="writeArgument"><el-input v-model="draft.writeArgument" /></el-form-item>
          </template>
        </fieldset>
        <div class="row">
          <el-checkbox v-model="draft.key">{{ t('model.keyLong') }}</el-checkbox>
          <el-checkbox v-model="draft.list">{{ t('model.listLong') }}</el-checkbox>
        </div>
      </el-form>
      <template #footer>
        <el-button @click="editing = null">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" @click="apply">{{ t('common.save') }}</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="adding" :title="t('model.addService')" width="440">
      <el-form ref="serviceForm" :model="service" :rules="serviceRules" label-position="top">
        <el-form-item :label="t('adm.model.kind')">
          <el-radio-group v-model="service.kind">
            <el-radio-button value="declared">{{ t('adm.model.declared') }}</el-radio-button>
            <el-radio-button value="tool">{{ t('adm.model.tool') }}</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item :label="service.kind === 'tool' ? t('adm.model.toolId') : t('model.id')" prop="id"><el-input v-model="service.id" /></el-form-item>
        <el-form-item :label="t('model.name')" prop="name"><el-input v-model="service.name" /></el-form-item>
        <el-checkbox v-if="service.kind === 'declared'" v-model="service.argument">{{ t('model.takesArguments') }}</el-checkbox>
        <el-checkbox v-model="service.hidden">{{ t('adm.model.hidden') }}</el-checkbox>
        <el-checkbox v-model="service.user_only">{{ t('adm.model.userOnly') }}</el-checkbox>
      </el-form>
      <template #footer>
        <el-button @click="adding = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" @click="addService">{{ t('common.save') }}</el-button>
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
.card {
  padding: var(--s-l);
}
.note {
  margin: calc(-1 * var(--s-xs)) 0 var(--s-s);
}
.ink {
  color: var(--c-ink);
}
.el-table .el-button + .el-button {
  margin-left: 6px;
}
.grid-pair {
  grid-template-columns: 1fr 1fr;
}
.mapping {
  margin: 0 0 var(--s-m);
  border: 1px solid var(--c-hairline);
  border-radius: var(--r-banner);
}
</style>
