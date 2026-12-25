<script setup lang="ts">
import type { TableInstance } from 'element-plus'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import type { Device, DeviceGroup, DeviceStatus, Product } from '@/api/types'
import AppIcon from '@/components/AppIcon.vue'
import AsyncState from '@/components/AsyncState.vue'
import CategoryIcon from '@/components/CategoryIcon.vue'
import OnlineMark from '@/components/OnlineMark.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatusTag from '@/components/StatusTag.vue'
import { act, confirmDanger } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import { useMediaQuery } from '@/lib/useMediaQuery'
import { toTree } from '@/lib/tree'
import { useAsync } from '@/lib/useAsync'
import AddDevices from './AddDevices.vue'

const { t } = useI18n()
const fmt = useFormat()
const route = useRoute()
const router = useRouter()

const filters = reactive({
  search: '',
  product_id: typeof route.query.product === 'string' ? route.query.product : '',
  status: '' as DeviceStatus | '',
  presence: '' as 'online' | 'offline' | '',
  group_id: '',
  sub: true,
})
const limit = ref(20)
/** Cursors of the pages passed, for going back: the API pages by cursor. */
const cursors = ref<string[]>([''])

const side = useAsync(async () => {
  const [products, groups] = await Promise.all([api.products.list(), api.devices.groups()])
  return { products, groups }
})

const page = useAsync(() =>
  api.devices.list({
    search: filters.search || undefined,
    product_id: filters.product_id || undefined,
    status: filters.status || undefined,
    online: filters.presence ? filters.presence === 'online' : undefined,
    group_id: filters.group_id || undefined,
    include_sub_devices: filters.sub,
    limit: limit.value,
    cursor: cursors.value[cursors.value.length - 1] || undefined,
  }),
)

function reset() {
  cursors.value = ['']
  selected.value = []
  void page.reload()
}
let typing: ReturnType<typeof setTimeout>
watch(() => filters.search, () => {
  clearTimeout(typing)
  typing = setTimeout(reset, 250)
})
watch(() => [filters.product_id, filters.status, filters.presence, filters.group_id, filters.sub, limit.value], reset)

const filtered = computed(() => !!(filters.search || filters.product_id || filters.status || filters.presence || filters.group_id || !filters.sub))
function clearFilters() {
  Object.assign(filters, { search: '', product_id: '', status: '', presence: '', group_id: '', sub: true })
}

function next() {
  if (!page.data.value?.next_cursor) return
  cursors.value.push(page.data.value.next_cursor)
  void page.reload()
}
function previous() {
  cursors.value.pop()
  void page.reload()
}

const products = computed(() => new Map<string, Product>(side.data.value?.products.map((p) => [p.id, p])))
const groups = computed(() => side.data.value?.groups ?? [])
const groupTree = computed(() => toTree(groups.value))
const groupPath = (id: string | null): string => {
  const byId = new Map<string, DeviceGroup>(groups.value.map((g) => [g.id, g]))
  const names: string[] = []
  for (let g = id ? byId.get(id) : undefined; g; g = g.parent_id ? byId.get(g.parent_id) : undefined) names.unshift(g.name)
  return names.join(' / ')
}

/** The one column that differs by kind of hardware. */
function summary(d: Device): string {
  if (d.parent_id) return t('device.summary.address', { address: d.address })
  if (d.child_count) return t('device.summary.children', { n: d.child_count }, d.child_count)
  return d.ip || '—'
}

/** Both requests of the page, so one retry recovers from a failed load. */
function retry() {
  if (side.error.value) void side.reload()
  void page.reload()
}

// Narrower windows give up the least used columns instead of scrolling.
const atLeastMedium = useMediaQuery('(min-width: 1180px)')
const atLeastLarge = useMediaQuery('(min-width: 1360px)')
const atLeastWide = useMediaQuery('(min-width: 1600px)')

const table = ref<TableInstance>()
const selected = ref<Device[]>([])
const ids = computed(() => selected.value.map((d) => d.id))
const adding = ref(false)
const moving = ref(false)
const moveTo = ref('')
const canUpgrade = computed(() => selected.value.some((d) => products.value.get(d.product_id)?.capabilities.includes('ota')))
const canAdd = computed(() => side.data.value?.products.some((p) => p.provisioning === 'pre_registered') ?? false)

async function done() {
  table.value?.clearSelection()
  selected.value = []
  await Promise.all([page.reload(), side.reload()])
}

async function bulk(action: 'enable' | 'disable' | 'upgrade' | 'remove') {
  const n = ids.value.length
  if (action !== 'enable' && !(await confirmDanger(t(`devices.confirm.${action}`, { n }, n), t(`devices.bulk.${action}`)))) return
  const run = {
    enable: () => api.devices.setStatus(ids.value, 'active'),
    disable: () => api.devices.setStatus(ids.value, 'disabled'),
    upgrade: () => api.devices.upgrade(ids.value),
    remove: () => api.devices.remove(ids.value),
  }[action]
  if (await act(run, t(`devices.done.${action}`))) await done()
}

async function move() {
  if (await act(() => api.devices.move(ids.value, moveTo.value || null), t('devices.done.move'))) {
    moving.value = false
    await done()
  }
}

function rowClick(row: Device, column: { type?: string } | null) {
  if (column?.type !== 'selection') void router.push(`/devices/${row.id}`)
}
</script>

<template>
  <PageHeader :title="t('nav.devices')" :subtitle="t('devices.subtitle')">
    <el-button v-if="canAdd" type="primary" @click="adding = true">
      <AppIcon name="plus" :size="14" class="lead" />{{ t('devices.add') }}
    </el-button>
  </PageHeader>

  <div class="layout" :class="{ 'no-groups': !groups.length }">
    <aside v-if="groups.length" class="card groups">
      <h2>{{ t('devices.groups') }}</h2>
      <button type="button" class="all" :class="{ on: !filters.group_id }" @click="filters.group_id = ''">{{ t('devices.allDevices') }}</button>
      <el-tree
        :data="groupTree"
        node-key="id"
        default-expand-all
        highlight-current
        :current-node-key="filters.group_id"
        :expand-on-click-node="false"
        @node-click="(node: DeviceGroup) => (filters.group_id = node.id)"
      >
        <template #default="{ data: node }">
          <span class="node"><span class="ellipsis" :title="node.name">{{ node.name }}</span><span class="tiny muted num">{{ node.device_count }}</span></span>
        </template>
      </el-tree>
    </aside>

    <section class="card">
      <div class="row filters">
        <el-input v-model="filters.search" class="search" clearable :placeholder="t('devices.search')" :aria-label="t('devices.search')">
          <template #prefix><AppIcon name="search" :size="14" /></template>
        </el-input>
        <el-select v-model="filters.product_id" :empty-values="[null, undefined]" class="product" filterable :aria-label="t('device.product')">
          <el-option value="" :label="t('devices.anyProduct')" />
          <el-option v-for="p in side.data.value?.products ?? []" :key="p.id" :value="p.id" :label="p.name" />
        </el-select>
        <el-select v-model="filters.status" :empty-values="[null, undefined]" class="small-select" :aria-label="t('device.statusLabel')">
          <el-option value="" :label="t('devices.anyStatus')" />
          <el-option v-for="s in ['active', 'inactive', 'disabled']" :key="s" :value="s" :label="t(`device.status.${s}`)" />
        </el-select>
        <el-select v-model="filters.presence" :empty-values="[null, undefined]" class="small-select" :aria-label="t('device.presenceLabel')">
          <el-option value="" :label="t('devices.anyPresence')" />
          <el-option value="online" :label="t('device.presence.online')" />
          <el-option value="offline" :label="t('device.presence.offline')" />
        </el-select>
        <el-checkbox v-if="groups.length" v-model="filters.sub">{{ t('devices.includeSub') }}</el-checkbox>
        <el-button v-if="filtered" link type="primary" @click="clearFilters">{{ t('common.clearFilters') }}</el-button>
      </div>

      <div v-if="selected.length" class="row bulk">
        <strong>{{ t('devices.selected', { n: selected.length }, selected.length) }}</strong>
        <span class="spacer" />
        <el-button v-if="groups.length" size="small" @click="moving = true">{{ t('devices.bulk.move') }}</el-button>
        <el-button size="small" @click="bulk('enable')">{{ t('devices.bulk.enable') }}</el-button>
        <el-button size="small" @click="bulk('disable')">{{ t('devices.bulk.disable') }}</el-button>
        <el-button v-if="canUpgrade" size="small" @click="bulk('upgrade')">{{ t('devices.bulk.upgrade') }}</el-button>
        <el-button size="small" type="danger" plain @click="bulk('remove')">{{ t('devices.bulk.remove') }}</el-button>
      </div>

      <AsyncState
        :loading="page.loading.value || side.loading.value && !side.data.value"
        :error="page.error.value ?? side.error.value"
        :rows="8"
        :empty="page.data.value?.items.length === 0"
        :empty-text="t(filtered ? 'devices.noMatch' : 'devices.none')"
        @retry="retry"
      >
        <template #empty-action>
          <el-button v-if="filtered" @click="clearFilters">{{ t('common.clearFilters') }}</el-button>
          <el-button v-else-if="canAdd" type="primary" @click="adding = true">{{ t('devices.add') }}</el-button>
        </template>
        <el-table ref="table" :data="page.data.value?.items" row-key="id" @selection-change="(v: Device[]) => (selected = v)" @row-click="rowClick">
          <el-table-column type="selection" width="40" />
          <el-table-column :label="t('device.name')" min-width="220">
            <template #default="{ row }">
              <div class="name" :class="{ child: row.parent_id }">
                <CategoryIcon :category="products.get(row.product_id)?.category ?? 'generic'" />
                <div class="name-text">
                  <router-link :to="`/devices/${row.id}`" class="ellipsis" :title="row.name" @click.stop>{{ row.name }}</router-link>
                  <span class="tiny muted mono ellipsis">{{ row.serial_number }}</span>
                </div>
              </div>
            </template>
          </el-table-column>
          <el-table-column v-if="atLeastMedium" :label="t('device.product')" min-width="130">
            <template #default="{ row }"><span class="clamp" :title="products.get(row.product_id)?.name">{{ products.get(row.product_id)?.name }}</span></template>
          </el-table-column>
          <el-table-column :label="t('device.presenceLabel')" min-width="134">
            <template #default="{ row }">
              <OnlineMark :device="row as Device" />
              <div class="tiny muted">{{ fmt.relative(row.last_seen_at) }}</div>
            </template>
          </el-table-column>
          <el-table-column :label="t('device.statusLabel')" width="100">
            <template #default="{ row }"><StatusTag :status="row.status" /></template>
          </el-table-column>
          <el-table-column :label="t('device.belongs')" min-width="142">
            <template #default="{ row }"><span class="clamp">{{ groupPath(row.group_id) || row.owner_label || '—' }}</span></template>
          </el-table-column>
          <el-table-column v-if="atLeastWide" :label="t('device.firmware')" width="90">
            <template #default="{ row }"><span class="num">{{ row.firmware_version || '—' }}</span></template>
          </el-table-column>
          <el-table-column v-if="atLeastLarge" :label="t('device.details')" min-width="122">
            <template #default="{ row }"><span class="num">{{ summary(row as Device) }}</span></template>
          </el-table-column>
        </el-table>
        <div class="row pager">
          <span class="muted small">{{ t('common.total', { n: fmt.number(page.data.value?.total ?? 0) }, page.data.value?.total ?? 0) }}</span>
          <span class="spacer" />
          <el-select v-model="limit" class="size" :aria-label="t('common.pageSize')">
            <el-option v-for="n in [20, 50, 100]" :key="n" :value="n" :label="t('common.perPage', { n })" />
          </el-select>
          <el-button :disabled="cursors.length === 1" @click="previous">{{ t('common.previous') }}</el-button>
          <span class="num small">{{ t('common.page', { n: cursors.length, total: Math.max(1, Math.ceil((page.data.value?.total ?? 0) / limit)) }) }}</span>
          <el-button :disabled="!page.data.value?.next_cursor" @click="next">{{ t('common.next') }}</el-button>
        </div>
      </AsyncState>
    </section>
  </div>

  <AddDevices v-if="adding" :products="side.data.value?.products ?? []" :groups="groups" @close="adding = false" @added="done" />

  <el-dialog v-model="moving" :title="t('devices.bulk.move')" width="420">
    <el-tree-select v-model="moveTo" :data="groupTree" node-key="id" :props="{ label: 'name' }" check-strictly default-expand-all clearable :placeholder="t('devices.noGroup')" style="width: 100%" />
    <template #footer>
      <el-button @click="moving = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" @click="move">{{ t('common.confirm') }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
.layout {
  display: grid;
  grid-template-columns: 200px minmax(0, 1fr);
  gap: var(--s-l);
  align-items: start;
}
.layout.no-groups {
  grid-template-columns: minmax(0, 1fr);
}
@media (max-width: 1100px) {
  .layout {
    grid-template-columns: 180px minmax(0, 1fr);
  }
}
.groups {
  padding: var(--s-l) var(--s-m);
}
.groups h2 {
  margin: 0 var(--s-xs) var(--s-s);
}
.all {
  width: 100%;
  padding: var(--s-xxs) var(--s-xs);
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--c-ink);
  text-align: left;
  cursor: pointer;
}
.all.on {
  background: var(--c-primary-tint);
  color: var(--c-primary-text);
  font-weight: 600;
}
.node {
  display: flex;
  flex: 1;
  justify-content: space-between;
  gap: var(--s-xs);
  min-width: 0;
  padding-right: var(--s-xs);
}
.filters {
  margin-bottom: var(--s-m);
}
.search {
  width: 240px;
}
.product {
  width: 200px;
}
.small-select {
  width: 130px;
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
.name {
  display: flex;
  align-items: center;
  gap: var(--s-s);
}
.name.child {
  padding-left: var(--s-l);
}
.name-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.clamp {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow-wrap: anywhere;
}
:deep(.el-table__row) {
  cursor: pointer;
}
.pager {
  justify-content: flex-end;
  margin-top: var(--s-m);
}
.size {
  width: 120px;
}
</style>
