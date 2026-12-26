<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Firmware } from '@/api/firmware'
import type { Product } from '@/api/types'
import { firmwareTone } from '@/lib/firmware'
import { useFormat } from '@/lib/format'
import { pickText } from '@/lib/localized'
import { compareVersions, devicesRunning } from '@/derive/firmware'
import { useAsync } from '@/lib/useAsync'
import { api } from '@/api'
import { useSession } from '@/stores/session'
import FirmwareDialog from './FirmwareDialog.vue'
import UploadDialog from './UploadDialog.vue'

const props = defineProps<{ products: Product[]; library: Firmware[] }>()
const emit = defineEmits<{ changed: [] }>()
const { t, locale } = useI18n()
const fmt = useFormat()
const session = useSession()
const manage = computed(() => session.can('firmware.manage'))

const product = ref('')
const counts = useAsync(() => api.firmware.versions())
const rows = computed(() =>
  props.library
    .filter((f) => !product.value || f.product_id === product.value)
    .sort((a, b) => a.product_id.localeCompare(b.product_id) || (compareVersions(b.version, a.version) ?? 0)),
)
const nameOf = (id: string) => props.products.find((p) => p.id === id)?.name ?? id

const uploading = ref(false)
const shown = ref<Firmware | null>(null)
const fresh = ref(false)

function open(item: Firmware, justUploaded = false) {
  fresh.value = justUploaded
  shown.value = item
}
function uploaded(item: Firmware) {
  uploading.value = false
  emit('changed')
  open(item, true)
}
/** Null when it was deleted. */
function changed(item: Firmware | null) {
  shown.value = item
  fresh.value = false
  emit('changed')
}
</script>

<template>
  <div class="stack">
    <div class="row toolbar">
      <el-select v-model="product" class="pick" :empty-values="[null, undefined]" :aria-label="t('fw.product')">
        <el-option value="" :label="t('fw.anyProduct')" />
        <el-option v-for="p in products" :key="p.id" :value="p.id" :label="p.name" />
      </el-select>
      <span class="spacer" />
      <el-button v-if="manage" type="primary" @click="uploading = true">{{ t('fw.upload.open') }}</el-button>
    </div>
    <section class="card">
      <p v-if="!rows.length" class="muted">{{ t('fw.empty') }}</p>
      <el-table v-else :data="rows" row-key="id">
        <el-table-column :label="t('fw.version')" min-width="90">
          <template #default="{ row }">
            <el-button v-if="row.version" link type="primary" class="num" :aria-label="`${t('fw.details')} ${row.version}`" @click="open(row as Firmware)">{{ row.version }}</el-button>
          </template>
        </el-table-column>
        <el-table-column :label="t('fw.state')" min-width="100">
          <template #default="{ row }">
            <el-tag v-if="row.status" :type="firmwareTone[row.status as Firmware['status']]" disable-transitions>{{ t(`fw.status.${row.status}`) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('fw.product')" min-width="160">
          <template #default="{ row }">{{ nameOf(row.product_id) }}</template>
        </el-table-column>
        <el-table-column :label="t('fw.board')" min-width="120">
          <template #default="{ row }">{{ row.board_type || t('fw.allBoards') }}</template>
        </el-table-column>
        <el-table-column :label="t('fw.component')" min-width="100">
          <template #default="{ row }">{{ row.component || t('fw.mainComponent') }}</template>
        </el-table-column>
        <el-table-column :label="t('fw.chip')" min-width="100">
          <template #default="{ row }">{{ row.chip || '—' }}</template>
        </el-table-column>
        <el-table-column :label="t('fw.runningOn')" min-width="90">
          <template #default="{ row }"><span class="num">{{ row.version && counts.data.value ? devicesRunning(counts.data.value, row as Firmware) : '—' }}</span></template>
        </el-table-column>
        <el-table-column :label="t('fw.size')" min-width="90">
          <template #default="{ row }"><span class="num">{{ fmt.bytes(row.size) }}</span></template>
        </el-table-column>
        <el-table-column :label="t('fw.checksum')" min-width="120">
          <template #default="{ row }"><span class="mono small" :title="row.sha256">{{ row.sha256.slice(0, 12) }}…</span></template>
        </el-table-column>
        <el-table-column :label="t('fw.notes')" min-width="220">
          <template #default="{ row }"><span class="ellipsis small">{{ pickText(row.release_notes, locale) || t('fw.noNotes') }}</span></template>
        </el-table-column>
      </el-table>
    </section>
    <UploadDialog v-if="uploading" :products="products" :initial-product="product" @done="uploaded" @close="uploading = false" />
    <FirmwareDialog v-if="shown" :key="shown.id" :item="shown" :product-name="nameOf(shown.product_id)" :fresh="fresh" @changed="changed" @close="shown = null" />
  </div>
</template>

<style scoped>
.toolbar {
  flex-wrap: wrap;
}
.pick {
  width: min(320px, 100%);
}
</style>
