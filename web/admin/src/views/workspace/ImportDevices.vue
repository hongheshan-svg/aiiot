<script setup lang="ts">
// Many devices from a CSV table: the server checks every row first, and
// registers all of them or none.
import type { UploadFile } from 'element-plus'
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import { idempotencyKey } from '@/api/http/client'
import type { ImportReport, Product } from '@/api/types'
import { downloadCsv, parseCsv, writeCsv } from '@/lib/csv'
import { errorDetails } from '@/lib/errors'
import { importResultTable, importRows, readBack } from '@/lib/importReport'
import '@/i18n/admin'

const props = defineProps<{ products: Product[] }>()
const emit = defineEmits<{ close: []; added: [] }>()
const { t } = useI18n()

/** The server's limits. */
const MAX_BYTES = 1024 * 1024 * 2
const MAX_ROWS = 1000

const registrable = computed(() => props.products.filter((p) => p.provisioning === 'pre_registered'))
const product = ref(registrable.value[0]?.key ?? '')
const fileName = ref('')
const csv = ref('')
const table = shallowRef<string[][]>([])
const report = shallowRef<ImportReport>()
const busy = ref(false)
const problem = ref('')
let attempt = ''

const columns = computed(() => table.value[0] ?? [])
const preview = computed(() => (report.value ? importRows(report.value, table.value) : []))
/** Refused rows first: they are what has to be mended. */
const shown = computed(() => [...preview.value].sort((a, b) => Number(!a.problems) - Number(!b.problems)).slice(0, 100))
/** Errors that belong to no row, such as an unknown column. */
const general = computed(() => report.value?.errors.filter((e) => !e.row || e.row > preview.value.length) ?? [])
const imported = computed(() => !!report.value && !report.value.dry_run && report.value.imported > 0)
const importable = computed(() => !!report.value && report.value.dry_run && !report.value.errors.length && report.value.total > 0)

async function send(dryRun: boolean) {
  busy.value = true
  problem.value = ''
  try {
    report.value = await api.devices.import({ product_key: product.value, csv: csv.value, dry_run: dryRun }, dryRun ? idempotencyKey() : attempt)
    if (report.value.imported) emit('added')
  } catch (e) {
    problem.value = errorDetails(e)
  }
  busy.value = false
}

async function load(name: string, text: string) {
  fileName.value = name
  table.value = readBack(parseCsv(text))
  csv.value = writeCsv(table.value)
  report.value = undefined
  problem.value = ''
  attempt = idempotencyKey()
  const rows = table.value.length - 1
  if (rows < 1) problem.value = t('adm.imp.empty')
  else if (rows > MAX_ROWS) problem.value = t('adm.imp.tooMany', { n: MAX_ROWS })
  else await send(true)
}

async function pick(file: UploadFile) {
  if (!file.raw) return
  if (file.raw.size > MAX_BYTES) problem.value = t('adm.imp.tooBig')
  else await load(file.name, await file.raw.text())
}

/** Another product makes another request. */
async function choose() {
  if (csv.value) await load(fileName.value, csv.value)
}

function template() {
  downloadCsv('devices.csv', [['device_key', 'serial_number', 'name', 'group_id', 'gateway_key', 'address'], ['SN-0001', 'SN-0001', '', '', '', '']])
}

function download() {
  const words = { row: t('add.line'), result: t('adm.imp.result'), ok: t('adm.imp.rowOk'), held: t('adm.imp.rowHeld'), done: t('adm.imp.rowDone') }
  downloadCsv('import-result.csv', importResultTable(report.value!, table.value, words))
}
</script>

<template>
  <el-dialog :model-value="true" :title="t('adm.imp.title')" width="min(880px, 94vw)" :close-on-click-modal="false" @close="emit('close')">
    <div class="stack">
      <p class="muted">{{ t('adm.imp.about') }}</p>
      <el-form label-position="top" @submit.prevent>
        <el-form-item :label="t('adm.imp.product')">
          <el-select v-model="product" :disabled="busy || imported" :aria-label="t('adm.imp.product')" @change="choose">
            <el-option v-for="p in registrable" :key="p.id" :value="p.key" :label="p.name" />
          </el-select>
        </el-form-item>
      </el-form>
      <template v-if="!imported">
        <el-upload drag :auto-upload="false" :show-file-list="false" accept=".csv,text/csv" :on-change="pick">
          <p>{{ t('add.drop') }}</p>
          <p class="small muted mono">device_key,serial_number,name,group_id,gateway_key,address</p>
        </el-upload>
        <el-button link type="primary" class="start" @click="template">{{ t('adm.imp.template') }}</el-button>
      </template>
      <el-alert v-if="problem" class="multiline" type="error" :closable="false" :title="problem" />
      <template v-if="report">
        <p class="small">{{ t('add.parsed', { file: fileName, n: report.total }, report.total) }}</p>
        <el-alert v-if="imported" type="success" show-icon :closable="false" :title="t('adm.imp.done', { n: report.imported }, report.imported)" />
        <el-alert v-else-if="report.errors.length" type="warning" show-icon :closable="false" :title="t('adm.imp.refused', { ok: report.valid, total: report.total })" />
        <el-alert v-else type="info" show-icon :closable="false" :title="t('adm.imp.ready', { n: report.valid }, report.valid)" />
        <el-alert v-for="(e, i) in general" :key="i" type="error" :closable="false" :title="[e.field, e.detail || e.code].filter(Boolean).join(': ')" />
        <el-table :data="shown" max-height="300" size="small">
          <el-table-column :label="t('add.line')" prop="row" width="80" />
          <el-table-column v-for="(c, i) in columns" :key="c" :label="c" min-width="110">
            <template #default="{ row }"><span class="mono small">{{ row.cells[i] }}</span></template>
          </el-table-column>
          <el-table-column :label="t('adm.imp.result')" min-width="220" fixed="right">
            <template #default="{ row }">
              <span v-if="row.problems" class="bad">{{ row.problems }}</span>
              <span v-else class="muted">{{ t(imported ? 'adm.imp.rowDone' : report.errors.length ? 'adm.imp.rowHeld' : 'adm.imp.rowOk') }}</span>
            </template>
          </el-table-column>
        </el-table>
        <p v-if="preview.length > shown.length" class="small muted">{{ t('adm.imp.more', { n: shown.length }) }}</p>
      </template>
    </div>
    <template #footer>
      <el-button v-if="report" @click="download">{{ t('adm.imp.download') }}</el-button>
      <el-button @click="emit('close')">{{ t(imported ? 'common.close' : 'common.cancel') }}</el-button>
      <el-button v-if="!imported" type="primary" :loading="busy" :disabled="!importable" @click="send(false)">{{ t('add.import') }}</el-button>
    </template>
  </el-dialog>
</template>

<style scoped>
p {
  margin: 0;
}
.start {
  align-self: flex-start;
}
.bad {
  color: var(--c-alert-text);
}
.multiline {
  white-space: pre-line;
}
</style>
