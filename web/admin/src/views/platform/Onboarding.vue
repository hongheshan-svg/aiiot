<script setup lang="ts">
// Adding hardware: what it is, how it connects, what it can do, what it has,
// how it is enrolled, and what the console will look like.
import { ElMessage } from 'element-plus'
import { computed, reactive, ref, toRaw, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import type { Capability, CapabilityPlugin, CatalogKind, CategoryInfo, Presentation, Product, ProtocolAdapter, ProvisioningMode, ThingModel, Tone } from '@/api/types'
import AppIcon from '@/components/AppIcon.vue'
import AsyncState from '@/components/AsyncState.vue'
import ConsolePreview from '@/components/ConsolePreview.vue'
import LineBadge from '@/components/LineBadge.vue'
import PageHeader from '@/components/PageHeader.vue'
import ThingModelEditor from '@/components/ThingModelEditor.vue'
import { act } from '@/lib/actions'
import { useLineWords } from '@/lib/lines'
import { productPath } from '@/lib/paths'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import { resolveLines, workspaces } from '@/workspaces/registry'
import ProtocolCard from './ProtocolCard.vue'
import '@/i18n/admin'

const { t, te } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()
const words = useLineWords()

const steps = ['basics', 'protocol', 'capabilities', 'model', 'provisioning', 'preview'] as const
const step = ref(0)
const current = computed(() => steps[step.value]!)

const NEW = '__new'
const form = reactive({
  name: '',
  line: '',
  category: '',
  kind: { name: '', icon: 'power', tone: 'green' as Tone },
  protocol: '',
  capabilities: [] as Capability[],
  template: 'empty',
  provisioning: '' as ProvisioningMode | '',
})
const model = ref<ThingModel>({ properties: [], events: [], services: [] })
const presentation = ref<Presentation>({})

const { data, loading, error, reload } = useAsync(async () => {
  const [catalog, products] = await Promise.all([api.catalog.get(), api.products.list()])
  return { catalog, products }
})

/** With the API a product is of a kind the server knows. */
const kinds = computed(() => data.value?.catalog.kinds)
const info = (k: CatalogKind): CategoryInfo => ({
  key: k.key, name: k.name, icon: 'chip', tone: 'slate', capabilities: k.capabilities, provisioning: [k.provisioning],
})

// Step 1: the line. Every written console is on offer, used here or not.
const lineOptions = computed(() => {
  if (kinds.value) {
    return resolveLines(kinds.value.map(info)).map((l) => ({
      id: l.id, name: words.name(l), note: t(l.generic ? 'ws.generic.badge' : 'platform.tailored'), icon: l.icon, tone: l.tone, categories: l.categories,
    }))
  }
  return [
  ...workspaces.map((w) => ({ id: w.id, name: t(`ws.${w.id}.name`), note: t('platform.tailored'), icon: w.icon, tone: w.tone, categories: w.categories })),
  ...session.lines.filter((l) => l.generic).map((l) => ({ id: l.id, name: words.name(l), note: t('ws.generic.badge'), icon: l.icon, tone: l.tone, categories: l.categories })),
  { id: NEW, name: t('wizard.newKind'), note: t('wizard.newKindNote'), icon: 'plus', tone: 'slate' as Tone, categories: [] as string[] },
  ]
})
function categoryLabel(line: string, key: string): string {
  const own = `ws.${line}.category.${key}`
  return te(own) ? t(own) : (kinds.value?.find((k) => k.key === key)?.name ?? key)
}
const chosen = computed(() => lineOptions.value.find((o) => o.id === form.line))
const module = computed(() => workspaces.find((w) => w.id === form.line))
const freshKey = `kind_${Date.now().toString(36)}`
const category = computed(() => (form.line === NEW ? freshKey : form.category))
function chooseLine(id: string) {
  form.line = id
  form.category = lineOptions.value.find((o) => o.id === id)?.categories[0] ?? ''
}
if (typeof route.query.line === 'string') chooseLine(route.query.line)
// A line named in the address is chosen again once the server's kinds are known.
watch(data, () => {
  if (form.line && kinds.value && !kinds.value.some((k) => k.key === form.category)) chooseLine(form.line)
})
// A known kind says what it starts with.
watch([() => form.category, kinds], () => {
  const kind = kinds.value?.find((k) => k.key === form.category)
  if (!kind) return
  form.protocol = kind.protocol ?? ''
  form.capabilities = [...kind.capabilities]
  form.provisioning = kind.provisioning
})

// Step 2 and 3: what the adapter allows.
const adapter = computed(() => data.value?.catalog.protocols.find((p) => p.id === form.protocol))
function reason(c: CapabilityPlugin): string {
  const a = adapter.value?.details
  const needs = c.details
  if (!a || !needs) return ''
  const protocol = t(`adapter.${form.protocol}.name`)
  if (needs.requires_sub_devices && !a.sub_devices) return t('wizard.why.subDevices', { protocol })
  const missing = needs.requires_media.find((m) => !a.media.includes(m))
  if (missing) return t('wizard.why.media', { protocol, media: t(`media.${missing}`) })
  if (!a.capabilities.includes(c.id)) return t('wizard.why.adapter', { protocol })
  const need = needs.requires.find((r) => !form.capabilities.includes(r))
  return need ? t('wizard.why.requires', { capability: t(`capability.${need}`) }) : ''
}
function toggle(c: CapabilityPlugin) {
  if (form.capabilities.includes(c.id)) {
    // What depends on it goes with it.
    const gone = new Set<Capability>([c.id])
    for (const other of data.value?.catalog.capabilities ?? []) if (other.details?.requires.some((r) => gone.has(r))) gone.add(other.id)
    form.capabilities = form.capabilities.filter((x) => !gone.has(x))
  } else if (!reason(c)) form.capabilities = [...form.capabilities, c.id]
}
function chooseProtocol(a: ProtocolAdapter) {
  if (form.protocol === a.id) return
  form.protocol = a.id
  if (!a.details) return
  form.capabilities = []
  form.provisioning = a.details.provisioning.length === 1 ? a.details.provisioning[0]! : ''
}

// Step 4: the category's own model, one from a template or another product, or empty.
const suggested = computed(() => data.value?.catalog.suggested?.[category.value])
const offersDefault = computed(() => !!suggested.value && !!(suggested.value.properties.length || suggested.value.services.length))
function template(id: string): { model: ThingModel; presentation: Presentation } {
  const name = (key: string) => t(`wizard.templates.fields.${key}`)
  if (id === 'switch') {
    return {
      model: {
        properties: [
          { id: 'power_on', name: name('switch'), type: 'bool', access: 'rw' },
          { id: 'power', name: name('power'), type: 'float', access: 'r', unit: 'W', min: 0, max: 2500 },
          { id: 'energy_today', name: name('energy'), type: 'float', access: 'r', unit: 'kWh' },
        ],
        events: [],
        services: [{ id: 'countdown', name: name('countdown'), source: 'model', input_schema: { type: 'object' } }],
      },
      presentation: { power_on: { key: true, list: true }, power: { key: true, list: true, aggregate: 'sum' }, energy_today: { key: true, aggregate: 'sum' } },
    }
  }
  if (id === 'sensor') {
    return {
      model: {
        properties: [
          { id: 'temperature', name: name('temperature'), type: 'float', access: 'r', unit: '℃', min: -20, max: 60 },
          { id: 'humidity', name: name('humidity'), type: 'float', access: 'r', unit: '%RH', min: 0, max: 100 },
          { id: 'interval', name: name('interval'), type: 'int', access: 'rw', unit: 's', min: 10, max: 3600 },
        ],
        events: [],
        services: [],
      },
      presentation: { temperature: { key: true, list: true }, humidity: { key: true, list: true, widget: 'gauge' } },
    }
  }
  if (id === 'suggested' && suggested.value) return { model: structuredClone(toRaw(suggested.value)), presentation: {} }
  const source = data.value?.products.find((p) => p.id === id)
  if (source) return { model: structuredClone(source.thing_model), presentation: structuredClone(source.presentation) }
  return { model: { properties: [], events: [], services: [] }, presentation: {} }
}
const copies = computed(() => data.value?.products.filter((p) => p.category === category.value) ?? [])
function applyTemplate(id: string) {
  form.template = id
  const next = template(id)
  model.value = next.model
  presentation.value = next.presentation
}
watch([category, offersDefault], ([now], [before]) => {
  const kept = now === before ? form.template !== 'empty' : ['switch', 'sensor'].includes(form.template)
  if (!kept) applyTemplate(offersDefault.value ? 'suggested' : 'empty')
})
/** Left as suggested, the model is not sent: the server applies the category's own. */
const untouched = computed(() => form.template === 'suggested' && JSON.stringify(model.value) === JSON.stringify(suggested.value))

const categoryInfo = computed<CategoryInfo>(() => {
  const own = session.context?.categories.find((c) => c.key === category.value)
  const w = module.value
  return {
    key: category.value,
    name: form.line === NEW ? form.kind.name.trim() : (own?.name ?? (w ? categoryLabel(w.id, category.value) : (chosen.value?.name ?? ''))),
    icon: form.line === NEW ? form.kind.icon : (own?.icon ?? w?.icon ?? 'chip'),
    tone: form.line === NEW ? form.kind.tone : (own?.tone ?? w?.tone ?? 'slate'),
    capabilities: form.capabilities,
    provisioning: form.provisioning ? [form.provisioning] : [],
  }
})
const draftLine = computed(() => resolveLines([categoryInfo.value])[0]!)
const draft = computed<Product>(() => ({
  id: 'draft', key: 'draft', name: form.name.trim(), category: category.value, protocol: form.protocol, capabilities: form.capabilities,
  provisioning: form.provisioning || 'pre_registered', require_proof: false, allow_plaintext_control: false, thing_model: model.value, presentation: presentation.value,
  protocol_config: null, default_agent_id: null, board_types: [], status: 'active', check_in_url: '', device_count: 0, created_at: '',
}))

/** Why the current step cannot be left yet; empty when it can. */
const missing = computed(() => {
  switch (current.value) {
    case 'basics':
      if (!form.name.trim()) return t('wizard.need.name')
      if (!form.line) return t('wizard.need.line')
      if (form.line === NEW && !form.kind.name.trim()) return t('wizard.need.kind')
      return ''
    case 'protocol':
      return form.protocol || kinds.value?.find((k) => k.key === form.category)?.protocol === null ? '' : t('wizard.need.protocol')
    case 'capabilities':
      return form.capabilities.length || kinds.value ? '' : t('wizard.need.capability')
    case 'provisioning':
      return form.provisioning ? '' : t('wizard.need.provisioning')
    default:
      return ''
  }
})

/** The adapter decides where it says; otherwise the server does, on saving. */
const offers = (mode: ProvisioningMode) => adapter.value?.details?.provisioning.includes(mode) ?? true

const busy = ref(false)
async function finish() {
  busy.value = true
  await act(async () => {
    const info = categoryInfo.value
    const created = await api.products.create({
      name: form.name,
      category: info.key,
      new_category: kinds.value || session.context?.categories.some((c) => c.key === info.key) ? null : { name: info.name, icon: info.icon, tone: info.tone },
      protocol: form.protocol,
      capabilities: form.capabilities,
      provisioning: form.provisioning as ProvisioningMode,
      thing_model: untouched.value ? undefined : model.value,
      presentation: presentation.value,
    })
    await session.refresh()
    const line = session.lines.find((l) => l.categories.includes(created.category))!
    ElMessage.success(t(kinds.value ? 'wizard.created' : 'wizard.done', { name: created.name, line: words.name(line) }))
    await router.push(productPath(line.id, created.id))
  })
  busy.value = false
}

const icons = ['power', 'gauge', 'wifi', 'bulb', 'bell', 'home', 'clock', 'volume', 'chip', 'shield']
const tones: Tone[] = ['green', 'blue', 'orange', 'purple', 'yellow', 'slate']
</script>

<template>
  <PageHeader :title="t('nav.onboarding')" :subtitle="t('wizard.subtitle')" />
  <el-alert v-if="!session.can('product.manage')" class="denied" type="info" show-icon :closable="false" :title="t('errors.admin.permission_denied')" />
  <AsyncState :loading="loading" :error="error" :rows="10" @retry="reload">
    <template v-if="data">
      <el-steps :active="step" finish-status="success" align-center class="steps">
        <el-step v-for="s in steps" :key="s" :title="t(`wizard.steps.${s}`)" />
      </el-steps>

      <section v-if="current === 'basics'" class="card">
        <el-form label-position="top" @submit.prevent>
          <el-form-item :label="t('wizard.productName')">
            <el-input v-model="form.name" class="narrow" maxlength="64" :placeholder="t('wizard.productNameHint')" :aria-label="t('wizard.productName')" />
          </el-form-item>
          <el-form-item :label="t('wizard.line')">
            <div class="choices" role="radiogroup" :aria-label="t('wizard.line')">
              <button v-for="o in lineOptions" :key="o.id" type="button" role="radio" :aria-checked="form.line === o.id" class="choice row-choice" :class="{ on: form.line === o.id }" @click="chooseLine(o.id)">
                <LineBadge :icon="o.icon" :tone="o.tone" :size="36" />
                <span><strong>{{ o.name }}</strong><span class="small muted">{{ o.note }}</span></span>
              </button>
            </div>
          </el-form-item>
          <p v-if="kinds && session.can('product.manage')" class="small">
            <router-link to="/platform/categories">{{ t('wizard.defineKind') }}</router-link>
          </p>
          <el-form-item v-if="chosen && chosen.categories.length > 1" :label="t('product.category')">
            <el-radio-group v-model="form.category">
              <el-radio-button v-for="c in chosen.categories" :key="c" :value="c">{{ categoryLabel(chosen.id, c) }}</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <template v-if="form.line === NEW">
            <el-form-item :label="t('wizard.kindName')">
              <el-input v-model="form.kind.name" class="narrow" maxlength="32" :placeholder="t('wizard.kindNameHint')" :aria-label="t('wizard.kindName')" />
            </el-form-item>
            <el-form-item :label="t('wizard.kindLook')">
              <div class="row">
                <button v-for="i in icons" :key="i" type="button" class="icon-choice" :class="{ on: form.kind.icon === i }" :aria-label="t(`wizard.icons.${i}`)" :aria-pressed="form.kind.icon === i" @click="form.kind.icon = i">
                  <AppIcon :name="i" />
                </button>
              </div>
              <div class="row tones">
                <button v-for="x in tones" :key="x" type="button" class="tone" :class="{ on: form.kind.tone === x }" :style="{ background: `var(--tone-${x})` }" :aria-label="t(`wizard.tones.${x}`)" :aria-pressed="form.kind.tone === x" @click="form.kind.tone = x" />
              </div>
            </el-form-item>
          </template>
        </el-form>
      </section>

      <div v-else-if="current === 'protocol'" class="choices wide" role="radiogroup" :aria-label="t('wizard.steps.protocol')">
        <ProtocolCard v-for="a in data.catalog.protocols" :key="a.id" :adapter="a" class="pick" :class="{ on: form.protocol === a.id }">
          <el-button class="pick-button" :type="form.protocol === a.id ? 'primary' : 'default'" role="radio" :aria-checked="form.protocol === a.id" :aria-label="a.id" @click="chooseProtocol(a)">
            {{ t(form.protocol === a.id ? 'wizard.chosen' : 'wizard.choose') }}
          </el-button>
        </ProtocolCard>
      </div>

      <div v-else-if="current === 'capabilities'" class="choices wide">
        <button
          v-for="c in data.catalog.capabilities"
          :key="c.id"
          type="button"
          class="card choice"
          :class="{ on: form.capabilities.includes(c.id), off: !!reason(c) }"
          :aria-pressed="form.capabilities.includes(c.id)"
          :aria-disabled="!!reason(c)"
          @click="toggle(c)"
        >
          <span class="head"><strong>{{ t(`capability.${c.id}`) }}</strong><span class="mark">{{ form.capabilities.includes(c.id) ? '✓' : '+' }}</span></span>
          <span class="small">{{ t(`capabilityInfo.${c.id}.text`) }}</span>
          <span class="small muted">{{ t('wizard.adds') }}{{ t(`capabilityInfo.${c.id}.adds`) }}</span>
          <span class="small muted">{{ t('catalog.needs') }}{{ t('common.colon') }}{{ t(`capabilityInfo.${c.id}.needs`) }}</span>
          <span v-if="reason(c)" class="why small"><AppIcon name="info" :size="14" />{{ reason(c) }}</span>
        </button>
      </div>

      <div v-else-if="current === 'model'" class="stack">
        <section class="card">
          <p class="muted lead">{{ t('wizard.modelNote') }}</p>
          <el-radio-group :model-value="form.template" :aria-label="t('wizard.template')" @change="(v: unknown) => applyTemplate(String(v))">
            <el-radio-button v-if="offersDefault" value="suggested">{{ t('adm.defaults.suggested') }}</el-radio-button>
            <el-radio-button value="empty">{{ t('wizard.templates.empty') }}</el-radio-button>
            <el-radio-button value="switch">{{ t('wizard.templates.switch') }}</el-radio-button>
            <el-radio-button value="sensor">{{ t('wizard.templates.sensor') }}</el-radio-button>
            <el-radio-button v-for="p in copies" :key="p.id" :value="p.id">{{ t('wizard.templates.copy', { name: p.name }) }}</el-radio-button>
          </el-radio-group>
        </section>
        <ThingModelEditor :model="model" :presentation="presentation" @save="(m: ThingModel, p?: Presentation) => ((model = m), p && (presentation = p))" @present="(p: Presentation) => (presentation = p)" />
      </div>

      <div v-else-if="current === 'provisioning'" class="choices wide" role="radiogroup" :aria-label="t('wizard.steps.provisioning')">
        <button
          v-for="mode in (['activation_code', 'pre_registered'] as const)"
          :key="mode"
          type="button"
          role="radio"
          class="card choice"
          :class="{ on: form.provisioning === mode, off: !offers(mode) }"
          :aria-checked="form.provisioning === mode"
          :aria-disabled="!offers(mode)"
          @click="offers(mode) && (form.provisioning = mode)"
        >
          <span class="head"><strong>{{ t(`provisioning.${mode}`) }}</strong><span class="mark">{{ form.provisioning === mode ? '✓' : '' }}</span></span>
          <span class="small">{{ t(`provisioning.help.${mode}`) }}</span>
          <span v-if="!offers(mode)" class="why small">
            <AppIcon name="info" :size="14" />{{ t('wizard.why.adapter', { protocol: t(`adapter.${form.protocol}.name`) }) }}
          </span>
        </button>
      </div>

      <div v-else class="stack">
        <section class="card summary">
          <LineBadge :icon="draftLine.icon" :tone="draftLine.tone" :size="44" />
          <div>
            <h2>{{ form.name }}</h2>
            <p class="small muted">
              {{ words.name(draftLine) }} · {{ t(draftLine.generic ? 'ws.generic.badge' : 'platform.tailored') }}<template v-if="form.protocol"> · {{ t(`adapter.${form.protocol}.name`) }}</template> ·
              {{ form.capabilities.map((c) => t(`capability.${c}`)).join(t('common.listSeparator')) }}
            </p>
            <p class="small">{{ t('wizard.noCode') }}</p>
          </div>
        </section>
        <ConsolePreview :line="draftLine" :product="draft" />
      </div>

      <div class="row foot">
        <el-button v-if="step > 0" @click="step--">{{ t('wizard.back') }}</el-button>
        <span class="spacer" />
        <span v-if="missing" class="small muted">{{ missing }}</span>
        <el-button v-if="step < steps.length - 1" type="primary" :disabled="!!missing" @click="step++">{{ t('wizard.next') }}</el-button>
        <el-button v-else type="primary" :loading="busy" :disabled="!session.can('product.manage')" @click="finish">{{ t('wizard.create') }}</el-button>
      </div>
    </template>
  </AsyncState>
</template>

<style scoped>
.denied {
  margin-bottom: var(--s-m);
}
.steps {
  margin-bottom: var(--s-l);
}
.narrow {
  max-width: 420px;
}
.choices {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: var(--s-m);
  width: 100%;
}
.choices.wide {
  grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
  gap: var(--s-l);
}
.choice {
  display: flex;
  flex-direction: column;
  gap: var(--s-xs);
  border: 2px solid var(--c-hairline);
  color: var(--c-regular);
  line-height: 20px;
  text-align: left;
  cursor: pointer;
}
.row-choice {
  flex-direction: row;
  align-items: center;
  padding: var(--s-m);
  border-radius: 14px;
  background: var(--c-surface);
}
.row-choice > span:last-child {
  display: flex;
  flex-direction: column;
}
.choice strong {
  color: var(--c-ink);
}
.choice.on {
  border-color: var(--c-primary);
  background: var(--c-primary-tint);
}
.choice.off {
  border-style: dashed;
  cursor: not-allowed;
}
.head {
  display: flex;
  justify-content: space-between;
  font-size: 16px;
}
.mark {
  font-weight: 700;
  color: var(--c-primary-text);
}
.why {
  display: flex;
  gap: 6px;
  margin-top: auto;
  color: var(--c-warning);
}
.pick {
  border: 2px solid transparent;
}
.pick.on {
  border-color: var(--c-primary);
}
.pick-button {
  align-self: flex-start;
  margin-top: var(--s-m);
}
.icon-choice {
  display: inline-flex;
  padding: var(--s-s);
  border: 2px solid var(--c-hairline);
  border-radius: 10px;
  background: transparent;
  color: var(--c-ink);
  cursor: pointer;
}
.icon-choice.on {
  border-color: var(--c-primary);
  background: var(--c-primary-tint);
}
.tones {
  width: 100%;
  margin-top: var(--s-s);
}
.tone {
  width: 30px;
  height: 30px;
  border: 3px solid var(--c-surface);
  border-radius: 50%;
  cursor: pointer;
}
.tone.on {
  box-shadow: 0 0 0 2px var(--c-ink);
}
.lead {
  margin-top: 0;
}
.summary {
  display: flex;
  gap: var(--s-l);
}
.summary p {
  margin: var(--s-xxs) 0 0;
}
.foot {
  position: sticky;
  bottom: 0;
  margin-top: var(--s-l);
  padding: var(--s-m) 0;
  background: var(--c-page);
}
</style>
