<script setup lang="ts">
// One list for every line. What its columns, filters and order are, and whether
// it is a tree, is the line module's list definition.
import { ElMessage, type TableInstance } from 'element-plus'
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import type { DeviceQuery, DeviceSort, Product, SiteNode } from '@/api/types'
import AppIcon from '@/components/AppIcon.vue'
import AsyncState from '@/components/AsyncState.vue'
import GenericNotice from '@/components/GenericNotice.vue'
import PageHeader from '@/components/PageHeader.vue'
import { act, confirmDanger } from '@/lib/actions'
import { chooseForCampaign } from '@/lib/firmware'
import { useFormat } from '@/lib/format'
import { useLineWords } from '@/lib/lines'
import { devicePath, linePath } from '@/lib/paths'
import { toTree } from '@/lib/tree'
import { useAsync } from '@/lib/useAsync'
import type { Line, ListContext, ListRow } from '@/workspaces/types'
import { useSession } from '@/stores/session'
import AddDevices from './AddDevices.vue'
import ClaimCodes from './ClaimCodes.vue'
import GroupsDialog from './GroupsDialog.vue'
import ImportDevices from './ImportDevices.vue'
import '@/i18n/admin'

const props = defineProps<{ line: Line }>()
const { t } = useI18n()
const fmt = useFormat()
const words = useLineWords()
const route = useRoute()
const router = useRouter()
const definition = props.line.module.list
const session = useSession()
/** The group filter's value for devices in no group. */
const UNGROUPED = '-'
const sorts = definition.sorts.filter((s) => api.features.deviceSorts.includes(s))
const manage = computed(() => session.can('device.manage'))
const grouping = ref(false)

const filters = reactive<Record<string, string | boolean>>(
  Object.fromEntries(definition.filters.map((f) => [f.id, f.options ? String(route.query[f.id] ?? '') : false])),
)
const search = ref('')
/** Filters every list has; a tree has its module's own. */
const common = reactive({ alarm: '', answering: '', group: '', subgroups: true })
const answering = props.line.categories.some((c) => props.line.module.traits?.(c).includes('gateway'))
function commonQuery(): Partial<DeviceQuery> {
  if (definition.tree) return {}
  return {
    alarm: (common.alarm || undefined) as DeviceQuery['alarm'],
    answering: common.answering ? common.answering === 'yes' : undefined,
    group_id: common.group && common.group !== UNGROUPED ? common.group : undefined,
    include_subgroups: common.group && common.group !== UNGROUPED ? common.subgroups : undefined,
    ungrouped: common.group === UNGROUPED ? true : undefined,
  }
}
const product = ref(typeof route.query.product === 'string' ? route.query.product : '')
const sort = ref<DeviceSort | undefined>(sorts[0])
const limit = ref(20)
/** Cursors of the pages passed, for going back: the API pages by cursor. */
const cursors = ref<string[]>([''])

const side = useAsync(async () => {
  const [products, groups, agents, metrics] = await Promise.all([
    api.products.list(),
    api.devices.groups(),
    props.line.capabilities.includes('voice') && api.features.agents ? api.agents.list() : Promise.resolve([]),
    api.lines.metrics(props.line.categories),
  ])
  return { products: products.filter((p) => props.line.categories.includes(p.category)), groups, agents, metrics }
})

function query(): Partial<DeviceQuery> {
  return definition.filters.reduce<Partial<DeviceQuery>>(
    (all, f) => (filters[f.id] ? { ...all, ...f.toQuery(String(filters[f.id])) } : all),
    { search: search.value || undefined, ...commonQuery() },
  )
}

async function loadPage(): Promise<{ rows: ListRow[]; total: number; next: string }> {
  const [page, products] = await Promise.all([
    api.devices.list({
      ...query(),
      categories: props.line.categories,
      product_id: product.value || undefined,
      sort: sort.value,
      limit: limit.value,
      cursor: cursors.value[cursors.value.length - 1] || undefined,
    }),
    api.products.list(),
  ])
  const summaries = await api.devices.summaries(page.items.map((d) => d.id))
  const rows = page.items.map((device) => ({
    id: device.id,
    device,
    product: products.find((p) => p.id === device.product_id),
    summary: summaries[device.id],
  }))
  return { rows, total: page.total ?? rows.length, next: page.next_cursor }
}

async function loadTree(): Promise<{ rows: ListRow[]; total: number; next: string }> {
  const { search: text, group_id, alarm, silent } = query()
  const [sites, products] = await Promise.all([
    api.devices.tree({ categories: props.line.categories, search: text, group_id, alarm, silent }),
    api.products.list(),
  ])
  const all = sites.flatMap((s) => s.gateways.flatMap((g) => [g.device, ...g.instruments]))
  const summaries = await api.devices.summaries(all.map((d) => d.id))
  const row = (device: (typeof all)[number]): ListRow => ({
    id: device.id,
    device,
    product: products.find((p) => p.id === device.product_id) as Product,
    summary: summaries[device.id],
  })
  const rows = sites.map((site: SiteNode) => ({
    id: `site-${site.id}`,
    site,
    children: site.gateways.map((g) => ({ ...row(g.device), children: g.instruments.map(row) })),
  }))
  return { rows, total: all.length, next: '' }
}

const page = useAsync(() => (definition.tree ? loadTree() : loadPage()))

function reset() {
  cursors.value = ['']
  selected.value = []
  void page.reload()
}
let typing: ReturnType<typeof setTimeout>
watch(search, () => {
  clearTimeout(typing)
  typing = setTimeout(reset, 250)
})
watch([() => ({ ...filters }), () => ({ ...common }), product, sort, limit], reset)

const filtered = computed(() => !!(search.value || product.value || common.alarm || common.answering || common.group || Object.values(filters).some(Boolean)))
function clearFilters() {
  for (const f of definition.filters) filters[f.id] = f.options ? '' : false
  search.value = ''
  product.value = ''
  Object.assign(common, { alarm: '', answering: '', group: '' })
}

function next() {
  if (!page.data.value?.next) return
  cursors.value.push(page.data.value.next)
  void page.reload()
}
function previous() {
  cursors.value.pop()
  void page.reload()
}

const context = computed<ListContext>(() => ({
  line: props.line,
  products: side.data.value?.products ?? [],
  agents: side.data.value?.agents ?? [],
  groups: groupPaths.value,
  metrics: side.data.value?.metrics,
  t: (key, named) => t(key, named ?? {}),
}))
const groups = computed(() => side.data.value?.groups ?? [])
const groupTree = computed(() => toTree(groups.value))
/** Groups with the path above them, for a plain select. */
const groupPaths = computed(() => {
  const byId = new Map(groups.value.map((g) => [g.id, g]))
  return groups.value.map((g) => {
    const names: string[] = []
    for (let at: typeof g | undefined = g; at; at = at.parent_id ? byId.get(at.parent_id) : undefined) names.unshift(at.name)
    return { ...g, name: names.join(' / ') }
  })
})

// Narrower windows give up the least used columns instead of scrolling.
const width = ref(window.innerWidth)
const measure = () => (width.value = window.innerWidth)
window.addEventListener('resize', measure)
onBeforeUnmount(() => window.removeEventListener('resize', measure))
const columns = computed(() => (side.data.value ? definition.columns(context.value).filter((c) => width.value >= (c.from ?? 0)) : []))

const table = ref<TableInstance>()
const selected = ref<ListRow[]>([])
const ids = computed(() => selected.value.map((r) => r.id))
const adding = ref(false)
const moving = ref(false)
const moveTo = ref('')
const importing = ref(false)
/** The devices a claim code can be made for, frozen when the dialog opens. */
const claiming = ref<{ devices: { id: string; name: string; device_key: string }[]; skipped: number }>()
const claimable = computed(() => selected.value.filter((r) => r.device && r.product?.provisioning === 'pre_registered' && !r.device.parent_id && !r.device.owner_label))
function claim() {
  const devices = claimable.value.map((r) => ({ id: r.device!.id, name: r.device!.name, device_key: r.device!.device_key }))
  claiming.value = { devices, skipped: selected.value.filter((r) => r.device).length - devices.length }
}
const canUpgrade = computed(() => session.can('firmware.manage') && selected.value.some((r) => r.product?.capabilities.includes('ota')))
const canAdd = computed(() => manage.value && (side.data.value?.products.some((p) => p.provisioning === 'pre_registered') ?? false))

async function done() {
  table.value?.clearSelection()
  selected.value = []
  await Promise.all([page.reload(), side.reload()])
}

/** Upgrading several devices is a campaign for exactly these. */
function upgradeSelected() {
  const devices = selected.value.flatMap((r) => (r.device && r.product?.capabilities.includes('ota') ? [r.device] : []))
  if (new Set(devices.map((d) => d.product_id)).size !== 1) {
    ElMessage.warning(t('devices.oneProduct'))
    return
  }
  chooseForCampaign({ productId: devices[0]!.product_id, deviceIds: devices.map((d) => d.id) })
  void router.push({ path: linePath(props.line.id, 'firmware'), query: { tab: 'campaigns', new: '1' } })
}

async function bulk(action: 'enable' | 'disable') {
  const n = ids.value.length
  if (action !== 'enable' && !(await confirmDanger(t(`devices.confirm.${action}`, { n }, n), t(`devices.bulk.${action}`)))) return
  const run = {
    enable: () => api.devices.setStatus(ids.value, 'active'),
    disable: () => api.devices.setStatus(ids.value, 'disabled'),
  }[action]
  if (await act(run, t(`devices.done.${action}`))) await done()
}

async function move() {
  if (await act(() => api.devices.move(ids.value, moveTo.value || null), t('devices.done.move'))) {
    moving.value = false
    await done()
  }
}

function rowClick(row: ListRow, column: { type?: string } | null) {
  if (column?.type === 'selection') return
  if (row.site) table.value?.toggleRowExpansion(row)
  else void router.push(devicePath(props.line.id, row.id))
}
function expand(gateways: boolean) {
  for (const site of page.data.value?.rows ?? []) {
    table.value?.toggleRowExpansion(site, true)
    for (const gateway of site.children ?? []) table.value?.toggleRowExpansion(gateway, gateways)
  }
}

function retry() {
  if (side.error.value) void side.reload()
  void page.reload()
}
</script>

<template>
  <PageHeader :title="t(`ws.${line.module.id}.menu.devices`)">
    <el-button v-if="session.can('group.manage')" @click="grouping = true">{{ t('groups.manage') }}</el-button>
    <el-button v-if="canAdd" @click="importing = true">{{ t('adm.imp.open') }}</el-button>
    <el-button v-if="canAdd" type="primary" @click="adding = true">
      <AppIcon name="plus" :size="14" class="lead" />{{ t('devices.add') }}
    </el-button>
  </PageHeader>
  <GenericNotice v-if="line.generic" />

  <section class="card">
    <div class="row filters">
      <el-input v-model="search" class="search" clearable :placeholder="t('devices.search')" :aria-label="t('devices.search')">
        <template #prefix><AppIcon name="search" :size="14" /></template>
      </el-input>
      <el-select v-if="!definition.tree && context.products.length > 1" v-model="product" :empty-values="[null, undefined]" class="select wide" :aria-label="t('device.product')">
        <el-option value="" :label="t('devices.anyProduct')" />
        <el-option v-for="p in context.products" :key="p.id" :value="p.id" :label="p.name" />
      </el-select>
      <template v-for="f in definition.filters" :key="f.id">
        <el-select v-if="f.options" v-model="filters[f.id]" :empty-values="[null, undefined]" class="select" :aria-label="t(f.label)">
          <el-option value="" :label="t(f.label)" />
          <el-option v-for="o in f.options(context)" :key="o.value" :value="o.value" :label="o.label" />
        </el-select>
        <el-checkbox v-else v-model="filters[f.id] as boolean">{{ t(f.label) }}</el-checkbox>
      </template>
      <template v-if="!definition.tree">
        <el-select v-model="common.alarm" :empty-values="[null, undefined]" class="select" :aria-label="t('adm.ops.anyAlarm')">
          <el-option value="" :label="t('adm.ops.anyAlarm')" />
          <el-option v-for="a in ['any', 'critical', 'warning', 'info', 'unacknowledged', 'none']" :key="a" :value="a" :label="t(`adm.ops.alarm.${a}`)" />
        </el-select>
        <el-select v-if="answering" v-model="common.answering" :empty-values="[null, undefined]" class="select" :aria-label="t('adm.ops.anyAnswering')">
          <el-option value="" :label="t('adm.ops.anyAnswering')" />
          <el-option value="yes" :label="t('adm.ops.answering')" />
          <el-option value="no" :label="t('adm.ops.silent')" />
        </el-select>
        <el-tree-select
          v-if="groups.length"
          v-model="common.group"
          class="select wide"
          :data="[{ id: '', name: t('adm.ops.anyGroup'), children: [] }, { id: UNGROUPED, name: t('devices.noGroup'), children: [] }, ...groupTree]"
          :empty-values="[null, undefined]"
          node-key="id"
          :props="{ label: 'name' }"
          check-strictly
          default-expand-all
          :aria-label="t('device.group')"
        />
        <el-checkbox v-if="common.group && common.group !== UNGROUPED" v-model="common.subgroups">{{ t('adm.ops.subgroups') }}</el-checkbox>
      </template>
      <el-button v-if="filtered" link type="primary" @click="clearFilters">{{ t('common.clearFilters') }}</el-button>
      <span class="spacer" />
      <el-select v-if="sorts.length > 1" v-model="sort" class="select" :aria-label="t('list.sort')">
        <el-option v-for="s in sorts" :key="s" :value="s" :label="t(`list.sorts.${s}`)" />
      </el-select>
      <template v-if="definition.tree">
        <el-button @click="expand(true)">{{ t('ws.industrial.list.expand') }}</el-button>
        <el-button @click="expand(false)">{{ t('ws.industrial.list.collapse') }}</el-button>
      </template>
    </div>

    <div v-if="selected.length && manage" class="row bulk">
      <strong>{{ t('devices.selected', { n: selected.length }, selected.length) }}</strong>
      <span class="spacer" />
      <el-button v-if="groups.length" size="small" @click="moving = true">{{ t('devices.bulk.move') }}</el-button>
      <el-button size="small" @click="bulk('enable')">{{ t('devices.bulk.enable') }}</el-button>
      <el-button size="small" @click="bulk('disable')">{{ t('devices.bulk.disable') }}</el-button>
      <el-button v-if="canUpgrade" size="small" @click="upgradeSelected">{{ t('devices.bulk.upgrade') }}</el-button>
      <el-button v-if="claimable.length" size="small" :disabled="claimable.length > 100" @click="claim">{{ t('adm.claim.title') }}</el-button>
    </div>

    <AsyncState
      :loading="page.loading.value || (side.loading.value && !side.data.value)"
      :error="page.error.value ?? side.error.value"
      :rows="8"
      :empty="page.data.value?.rows.length === 0"
      :empty-text="filtered ? t('devices.noMatch') : t('line.noDevices', { devices: words.devices(line) })"
      @retry="retry"
    >
      <template #empty-action>
        <el-button v-if="filtered" @click="clearFilters">{{ t('common.clearFilters') }}</el-button>
        <el-button v-else-if="canAdd" type="primary" @click="adding = true">{{ t('devices.add') }}</el-button>
      </template>
      <el-table
        ref="table"
        :data="page.data.value?.rows"
        row-key="id"
        default-expand-all
        :tree-props="{ children: 'children' }"
        :row-class-name="({ row }: { row: ListRow }) => (row.site ? 'site-row' : '')"
        @selection-change="(v: ListRow[]) => (selected = v)"
        @row-click="rowClick"
      >
        <el-table-column v-if="manage" type="selection" width="40" :selectable="(row: ListRow) => !!row.device" />
        <el-table-column v-for="c in columns" :key="c.id" :label="c.literal ? c.label : t(c.label)" :min-width="c.minWidth">
          <template #default="{ row }">
            <component :is="definition.cell" :column="c.id" :row="row" />
          </template>
        </el-table-column>
      </el-table>
      <div class="row pager">
        <span class="muted small">{{ t('common.total', { n: fmt.number(page.data.value?.total ?? 0) }, page.data.value?.total ?? 0) }}</span>
        <template v-if="!definition.tree">
          <span class="spacer" />
          <el-select v-model="limit" class="size" :aria-label="t('common.pageSize')">
            <el-option v-for="n in [20, 50, 100]" :key="n" :value="n" :label="t('common.perPage', { n })" />
          </el-select>
          <el-button :disabled="cursors.length === 1" @click="previous">{{ t('common.previous') }}</el-button>
          <span class="num small">{{ t('common.page', { n: cursors.length, total: Math.max(1, Math.ceil((page.data.value?.total ?? 0) / limit)) }) }}</span>
          <el-button :disabled="!page.data.value?.next" @click="next">{{ t('common.next') }}</el-button>
        </template>
      </div>
    </AsyncState>
  </section>

  <AddDevices v-if="adding" :line="line" :products="context.products" :groups="groups" @close="adding = false" @added="done" />
  <ImportDevices v-if="importing" :products="context.products" @close="importing = false" @added="done" />
  <ClaimCodes v-if="claiming" :devices="claiming.devices" :skipped="claiming.skipped" @close="claiming = undefined" />
  <GroupsDialog v-if="grouping" :groups="groups" @close="grouping = false" @changed="done" />

  <el-dialog v-model="moving" :title="t('devices.bulk.move')" width="420">
    <el-tree-select v-model="moveTo" :data="groupTree" node-key="id" :props="{ label: 'name' }" check-strictly default-expand-all clearable :placeholder="t('devices.noGroup')" style="width: 100%" />
    <template #footer>
      <el-button @click="moving = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" @click="move">{{ t('common.confirm') }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.filters {
  margin-bottom: var(--s-m);
}
.search {
  width: 240px;
}
.select {
  width: 160px;
}
.select.wide {
  width: 210px;
}
.bulk {
  margin-bottom: var(--s-s);
  padding: var(--s-xs) var(--s-m);
  border-radius: var(--r-banner);
  background: var(--c-primary-tint);
  color: var(--c-ink);
}
.lead {
  margin-right: 6px;
}
:deep(.el-table__row) {
  cursor: pointer;
}
/* In a tree the name stays beside its indent and is cut short, never wrapped under it. */
:deep(.el-table__body .cell:has(> .el-table__expand-icon, > .el-table__placeholder)) {
  display: flex;
  align-items: center;
}
:deep(.cell > .el-table__indent),
:deep(.cell > .el-table__placeholder),
:deep(.cell > .el-table__expand-icon) {
  flex: none;
}
:deep(.site-row) {
  --el-table-tr-bg-color: var(--c-round-off);
}
.pager {
  justify-content: flex-end;
  margin-top: var(--s-m);
}
.size {
  width: 150px;
}
</style>
