<script setup lang="ts">
// How the app shows the product: what is left empty comes from the category and
// the thing model. The preview beside the form follows every change.
import { ElMessage } from 'element-plus'
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Display, DisplaySection, Product } from '@/api/types'
import AppPreview from '@/components/AppPreview.vue'
import AsyncState from '@/components/AsyncState.vue'
import IconPicker from '@/components/IconPicker.vue'
import OrderedPick from '@/components/OrderedPick.vue'
import { cleanDisplay, generatedSections, MAX_CARD, MAX_SECTIONS, cardIds, type FallbackWords } from '@/derive/appDisplay'
import { act, confirmDanger } from '@/lib/actions'
import { errorDetails } from '@/lib/errors'
import { pickText, tagOf, withText } from '@/lib/localized'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import '@/i18n/admin'

const props = defineProps<{ product: Product; hasDefaults: boolean }>()
const emit = defineEmits<{ defaults: [] }>()
const { t, locale } = useI18n()
const session = useSession()
const manage = computed(() => session.can('product.manage'))

const draft = ref<Display>({})
const stored = ref('{}')
const { data, loading, error, reload } = useAsync(async () => {
  const [display, catalog, own] = await Promise.all([api.products.display(props.product.id), api.catalog.get(), api.categories.list()])
  draft.value = structuredClone(display)
  stored.value = JSON.stringify(display)
  return { catalog, category: own.find((c) => c.key === props.product.category) }
})
const dirty = computed(() => JSON.stringify(draft.value) !== stored.value)

const model = computed(() => props.product.thing_model)
/** Module names come from the server's kinds (a module defaults to the category), or are typed. */
const modules = computed(() => [...new Set((data.value?.catalog.kinds ?? []).map((k) => k.key).concat(props.product.category))])

const WORDS = ['thing', 'bind', 'unbind'] as const
const LANGUAGES = [{ tag: 'zh-CN', key: 'zh' }, { tag: 'en', key: 'en' }] as const
type Text = Record<string, string> | undefined
const textIn = (text: Text, tag: string) => text?.[tagOf(text, tag) ?? ''] ?? ''
/** What a box left empty leads to: the app shows the other language's text, or the model's. */
const missing = (text: Text, tag: string, otherwise: string) => t('adm.disp.untranslated', { text: pickText(text, tag) || otherwise })

const fallbackIn = (language: string): FallbackWords => {
  const say = (key: string, named: Record<string, unknown> = {}) => t(`adm.disp.app.${key}`, named, { locale: language })
  const category = data.value?.category
  return {
    thing: say('thing'), bind: say('bind'), unbind: say('unbind'),
    category: category ? pickText(category.names, language) : undefined,
    named: (kind, thing) => say(kind === 'bind' ? 'bindNamed' : 'unbindNamed', { thing }),
    status: say('status'), controls: say('controls'), actions: say('actions'),
  }
}

function setWord(kind: (typeof WORDS)[number], tag: string, value: string) {
  draft.value.words = { ...draft.value.words, [kind]: withText(draft.value.words?.[kind], tag, value) }
}

const propertyOptions = computed(() => model.value.properties.map((p) => ({ value: p.id, label: pickText(draft.value.properties?.[p.id]?.name, locale.value) || p.name })))
const cardOptions = computed(() => propertyOptions.value.filter((o) => model.value.properties.find((p) => p.id === o.value)!.type !== 'json'))
const services = computed(() => model.value.services.filter((s) => !s.hidden))
const serviceOptions = computed(() => services.value.map((s) => ({ value: s.id, label: pickText(draft.value.services?.[s.id]?.name, locale.value) || s.name })))

const ownCard = computed({
  get: () => draft.value.card !== undefined,
  set: (on: boolean) => (draft.value.card = on ? cardIds(draft.value, model.value, props.product.presentation) : undefined),
})
const ownSections = computed({
  get: () => draft.value.sections !== undefined,
  set: (on: boolean) => {
    const title = (kind: string) => Object.fromEntries(LANGUAGES.map(({ tag }) => [tag, t(`adm.disp.app.${kind}`, {}, { locale: tag })]))
    draft.value.sections = on ? generatedSections(model.value, title) : undefined
  },
})
function addSection() {
  draft.value.sections = [...(draft.value.sections ?? []), { title: {}, properties: [], services: [] }]
}
function moveSection(at: number, by: number) {
  const next = [...draft.value.sections!]
  next.splice(at + by, 0, ...next.splice(at, 1))
  draft.value.sections = next
}
const setTitle = (s: DisplaySection, tag: string, value: string) => (s.title = withText(s.title, tag, value) ?? {})

const property = (id: string) => ((draft.value.properties ??= {})[id] ??= {})
const service = (id: string) => ((draft.value.services ??= {})[id] ??= {})
const answer = (v: boolean | undefined) => (v === undefined ? '' : v ? 'yes' : 'no')
const confirmFrom = (v: string) => (v === '' ? undefined : v === 'yes')
function setOption(id: string, value: string, tag: string, text: string) {
  const options = { ...property(id).options } as Record<string, Record<string, string>>
  const next = withText(options[value], tag, text)
  if (next) options[value] = next
  else delete options[value]
  property(id).options = options
}

const busy = ref(false)
const problem = ref('')
async function save() {
  problem.value = ''
  const sections = draft.value.sections ?? []
  const untitled = sections.some((s) => !Object.keys(s.title).length)
  if (untitled) return void (problem.value = t('adm.disp.needTitle'))
  busy.value = true
  try {
    const clean = cleanDisplay(draft.value, model.value, props.product.capabilities.includes('mcp'))
    const saved = await api.products.setDisplay(props.product.id, clean)
    draft.value = structuredClone(saved)
    stored.value = JSON.stringify(saved)
    ElMessage.success(t('common.saved'))
  } catch (e) {
    problem.value = errorDetails(e)
  }
  busy.value = false
}
async function clear() {
  if (!(await confirmDanger(t('adm.disp.clearConfirm'), t('adm.disp.clear')))) return
  if (await act(() => api.products.setDisplay(props.product.id, {}), t('common.saved'))) await reload()
}
</script>

<template>
  <AsyncState :loading="loading && !data" :error="error" :rows="8" @retry="reload">
    <div v-if="data" class="layout">
      <div class="stack form">
        <section class="card">
          <div class="card-head">
            <h2>{{ t('adm.disp.look') }}</h2>
            <el-button v-if="hasDefaults && manage" @click="emit('defaults')">{{ t('adm.defaults.button') }}</el-button>
          </div>
          <p class="small muted">{{ t('adm.disp.about') }}</p>
          <el-form label-position="top" :disabled="!manage" @submit.prevent>
            <el-form-item :label="t('adm.disp.module')">
              <el-select v-model="draft.module" filterable allow-create clearable default-first-option :empty-values="['', null, undefined]" :value-on-clear="''" :placeholder="product.category" :aria-label="t('adm.disp.module')">
                <el-option v-for="m in modules" :key="m" :value="m" :label="m" />
              </el-select>
              <span class="small muted">{{ t('adm.disp.moduleHint') }}</span>
            </el-form-item>
            <el-form-item :label="t('adm.disp.icon')">
              <IconPicker :model-value="draft.icon ?? ''" :label="t('adm.disp.icon')" :disabled="!manage" @update:model-value="(v: string) => (draft.icon = v)" />
            </el-form-item>
            <el-form-item :label="t('adm.disp.accent')">
              <span class="row">
                <el-color-picker :model-value="draft.accent_color || null" :aria-label="t('adm.disp.accent')" @change="(v: string | null) => (draft.accent_color = v ?? undefined)" />
                <el-input :model-value="draft.accent_color ?? ''" class="hex" maxlength="7" placeholder="#RRGGBB" :aria-label="t('adm.disp.accent')" @update:model-value="(v: string) => (draft.accent_color = v || undefined)" />
              </span>
            </el-form-item>
          </el-form>
        </section>

        <section class="card">
          <div class="card-head"><h2>{{ t('adm.disp.words') }}</h2></div>
          <div v-for="w in WORDS" :key="w" class="pair">
            <span class="small">{{ t(`adm.disp.word.${w}`) }}</span>
            <el-input
              v-for="l in LANGUAGES"
              :key="l.tag"
              :model-value="textIn(draft.words?.[w], l.tag)"
              :disabled="!manage"
              maxlength="64"
              :placeholder="pickText(draft.words?.[w], l.tag) ? missing(draft.words?.[w], l.tag, '') : fallbackIn(l.tag)[w]"
              :aria-label="`${t(`adm.disp.word.${w}`)} ${t(`adm.disp.${l.key}`)}`"
              @update:model-value="(v: string) => setWord(w, l.tag, v)"
            />
          </div>
        </section>

        <section class="card">
          <div class="card-head">
            <h2>{{ t('adm.disp.card') }}</h2>
            <el-switch v-model="ownCard" :disabled="!manage" :active-text="t('adm.disp.choose')" />
          </div>
          <p class="small muted">{{ t('adm.disp.cardHint', { n: MAX_CARD }) }}</p>
          <OrderedPick v-if="draft.card" v-model="draft.card" :options="cardOptions" :limit="MAX_CARD" :disabled="!manage" :label="t('adm.disp.addValue')" />
        </section>

        <section class="card">
          <div class="card-head">
            <h2>{{ t('adm.disp.sections') }}</h2>
            <el-switch v-model="ownSections" :disabled="!manage" :active-text="t('adm.disp.arrange')" />
          </div>
          <p class="small muted">{{ t('adm.disp.sectionsHint') }}</p>
          <div v-for="(s, i) in draft.sections ?? []" :key="i" class="section">
            <div class="row">
              <el-input
                v-for="l in LANGUAGES"
                :key="l.tag"
                class="title"
                :model-value="textIn(s.title, l.tag)"
                :disabled="!manage"
                maxlength="64"
                :placeholder="`${t('adm.disp.sectionTitle')} ${t(`adm.disp.${l.key}`)}`"
                :aria-label="`${t('adm.disp.sectionTitle')} ${i + 1} ${t(`adm.disp.${l.key}`)}`"
                @update:model-value="(v: string) => setTitle(s, l.tag, v)"
              />
              <span class="spacer" />
              <template v-if="manage">
                <el-button link :disabled="i === 0" @click="moveSection(i, -1)">{{ t('adm.disp.moveUp') }}</el-button>
                <el-button link :disabled="i === draft.sections!.length - 1" @click="moveSection(i, 1)">{{ t('adm.disp.moveDown') }}</el-button>
                <el-button link type="danger" @click="draft.sections!.splice(i, 1)">{{ t('common.delete') }}</el-button>
              </template>
            </div>
            <div class="picks">
              <OrderedPick :model-value="s.properties ?? []" :options="propertyOptions" :disabled="!manage" :label="t('adm.disp.addValue')" @update:model-value="(v: string[]) => (s.properties = v)" />
              <OrderedPick v-if="services.length" :model-value="s.services ?? []" :options="serviceOptions" :disabled="!manage" :label="t('adm.disp.addService')" @update:model-value="(v: string[]) => (s.services = v)" />
            </div>
            <el-checkbox :model-value="!!s.trend" :disabled="!manage" @update:model-value="(v: unknown) => (s.trend = !!v)">{{ t('adm.disp.trend') }}</el-checkbox>
          </div>
          <el-button v-if="draft.sections && manage" :disabled="draft.sections.length >= MAX_SECTIONS" @click="addSection">{{ t('adm.disp.addSection') }}</el-button>
        </section>

        <section v-if="model.properties.length || services.length" class="card">
          <div class="card-head"><h2>{{ t('adm.disp.names') }}</h2></div>
          <p class="small muted">{{ t('adm.disp.namesHint') }}</p>
          <div v-for="p in model.properties" :key="`p.${p.id}`" class="item">
            <div class="pair">
              <span class="mono small ellipsis" :title="p.id">{{ p.id }}</span>
              <el-input
                v-for="l in LANGUAGES"
                :key="l.tag"
                :model-value="textIn(draft.properties?.[p.id]?.name, l.tag)"
                :disabled="!manage"
                maxlength="64"
                :placeholder="missing(draft.properties?.[p.id]?.name, l.tag, p.name)"
                :aria-label="`${p.id} ${t(`adm.disp.${l.key}`)}`"
                @update:model-value="(v: string) => (property(p.id).name = withText(property(p.id).name, l.tag, v))"
              />
            </div>
            <div v-for="o in p.options ?? []" :key="o.value" class="pair option">
              <span class="mono tiny ellipsis">= {{ o.value }}</span>
              <el-input
                v-for="l in LANGUAGES"
                :key="l.tag"
                size="small"
                :model-value="textIn(draft.properties?.[p.id]?.options?.[o.value] as Text, l.tag)"
                :disabled="!manage"
                maxlength="64"
                :placeholder="missing(draft.properties?.[p.id]?.options?.[o.value] as Text, l.tag, o.name ?? o.value)"
                :aria-label="`${p.id} ${o.value} ${t(`adm.disp.${l.key}`)}`"
                @update:model-value="(v: string) => setOption(p.id, o.value, l.tag, v)"
              />
            </div>
            <div v-if="p.access === 'rw'" class="row choice">
              <span class="small muted">{{ t('adm.disp.confirm') }}</span>
              <el-select :model-value="answer(draft.properties?.[p.id]?.confirm)" :empty-values="[null, undefined]" :disabled="!manage" size="small" class="short" :aria-label="`${p.id} ${t('adm.disp.confirm')}`" @change="(v: string) => (property(p.id).confirm = confirmFrom(v))">
                <el-option value="" :label="t('adm.disp.byDefault')" />
                <el-option value="yes" :label="t('adm.disp.ask')" />
                <el-option value="no" :label="t('adm.disp.noAsk')" />
              </el-select>
            </div>
          </div>
          <div v-for="s in services" :key="`s.${s.id}`" class="item">
            <div class="pair">
              <span class="mono small ellipsis" :title="s.id">{{ s.id }}</span>
              <el-input
                v-for="l in LANGUAGES"
                :key="l.tag"
                :model-value="textIn(draft.services?.[s.id]?.name, l.tag)"
                :disabled="!manage"
                maxlength="64"
                :placeholder="missing(draft.services?.[s.id]?.name, l.tag, s.name)"
                :aria-label="`${s.id} ${t(`adm.disp.${l.key}`)}`"
                @update:model-value="(v: string) => (service(s.id).name = withText(service(s.id).name, l.tag, v))"
              />
            </div>
            <div class="row choice">
              <span class="small muted">{{ t('adm.disp.control') }}</span>
              <el-select :model-value="draft.services?.[s.id]?.widget ?? ''" :empty-values="[null, undefined]" :disabled="!manage" size="small" class="short" :aria-label="`${s.id} ${t('adm.disp.control')}`" @change="(v: string) => (service(s.id).widget = (v || undefined) as 'button' | undefined)">
                <el-option value="" :label="t('adm.disp.byDefault')" />
                <el-option value="button" :label="t('adm.disp.button')" />
                <el-option value="form" :label="t('adm.disp.formWidget')" />
              </el-select>
              <span class="small muted">{{ t('adm.disp.confirm') }}</span>
              <el-select :model-value="answer(draft.services?.[s.id]?.confirm)" :empty-values="[null, undefined]" :disabled="!manage" size="small" class="short" :aria-label="`${s.id} ${t('adm.disp.confirm')}`" @change="(v: string) => (service(s.id).confirm = confirmFrom(v))">
                <el-option value="" :label="t('adm.disp.byDefault')" />
                <el-option value="yes" :label="t('adm.disp.ask')" />
                <el-option value="no" :label="t('adm.disp.noAsk')" />
              </el-select>
            </div>
          </div>
        </section>

        <el-alert v-if="problem" class="multiline" type="error" :closable="false" :title="problem" />
        <div v-if="manage" class="row bar">
          <el-button @click="clear">{{ t('adm.disp.clear') }}</el-button>
          <span class="spacer" />
          <span v-if="dirty" class="small muted">{{ t('adm.disp.unsaved') }}</span>
          <el-button type="primary" :loading="busy" :disabled="!dirty" @click="save">{{ t('common.save') }}</el-button>
        </div>
      </div>
      <AppPreview class="card aside" :display="draft" :product="product" :words-for="fallbackIn" :icon="data.category?.icon" :accent="data.category?.color" />
    </div>
  </AsyncState>
</template>

<style scoped>
.layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: var(--s-l);
  align-items: start;
}
.aside {
  position: sticky;
  top: var(--s-m);
  max-height: calc(100vh - 24px);
  overflow-y: auto;
}
p {
  margin-top: 0;
}
.hex {
  width: 130px;
}
.pair {
  display: grid;
  grid-template-columns: 130px minmax(0, 1fr) minmax(0, 1fr);
  align-items: center;
  gap: var(--s-s);
  margin-bottom: var(--s-xs);
}
.section,
.item {
  margin-bottom: var(--s-m);
  padding-bottom: var(--s-s);
  border-bottom: 1px solid var(--c-hairline);
}
.title {
  width: 170px;
}
.picks {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: var(--s-m);
  margin: var(--s-s) 0;
}
.choice {
  gap: var(--s-s);
  padding-left: 140px;
}
.short {
  width: 150px;
}
.bar {
  gap: var(--s-s);
}
.multiline {
  white-space: pre-line;
}
@media (max-width: 1100px) {
  .layout {
    grid-template-columns: minmax(0, 1fr);
  }
  .aside {
    position: static;
    max-height: none;
  }
}
</style>
