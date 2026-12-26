<script setup lang="ts">
// Makes claim codes for one device or several. The codes are in this dialog and
// nowhere else: closing it forgets them, and the server keeps only their hashes.
import { ElMessage } from 'element-plus'
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import { ApiError } from '@/api/services'
import type { ClaimCode } from '@/api/types'
import { claimErrors, claimRows } from '@/lib/claim'
import { downloadCsv } from '@/lib/csv'
import { confirmDanger } from '@/lib/actions'
import { errorDetails } from '@/lib/errors'
import { useFormat } from '@/lib/format'
import '@/i18n/admin'

const props = defineProps<{ devices: { id: string; name: string; device_key: string }[]; skipped?: number }>()
const emit = defineEmits<{ close: []; made: [expiresAt: string | null] }>()
const { t } = useI18n()
const fmt = useFormat()

const lifetimes = [0, 86_400, 7 * 86_400, 30 * 86_400]
const lifetime = ref(30 * 86_400)
const codes = shallowRef<ClaimCode[]>([])
/** Downloaded, printed or copied. */
const saved = ref(false)
const busy = ref(false)
const problem = ref('')

const nameOf = (id: string) => props.devices.find((d) => d.id === id)?.name ?? id
const expiry = (at: string | null) => (at ? fmt.dateTime(at) : t('adm.claim.never'))
const headings = computed(() => [t('device.name'), t('device.deviceKey'), t('adm.claim.code'), t('adm.claim.expires')])

async function make() {
  busy.value = true
  problem.value = ''
  try {
    const expires = lifetime.value || undefined
    const ids = props.devices.map((d) => d.id)
    codes.value = ids.length === 1 ? [await api.devices.createClaimCode(ids[0]!, expires)] : await api.devices.createClaimCodes(ids, expires)
    emit('made', codes.value[0]?.expires_at ?? null)
  } catch (e) {
    const refused = e instanceof ApiError ? claimErrors(e.fields, props.devices) : []
    problem.value = refused.length ? t('adm.claim.refused', { names: refused.join(t('common.listSeparator')) }) : errorDetails(e)
  }
  busy.value = false
}

function download() {
  downloadCsv('claim-codes.csv', claimRows(codes.value, headings.value, nameOf, expiry))
  saved.value = true
}
function print() {
  window.print()
  saved.value = true
}
async function copy(code: string) {
  try {
    await navigator.clipboard.writeText(code)
    ElMessage.success(t('common.copied'))
    if (codes.value.length === 1) saved.value = true
  } catch {
    ElMessage.error(t('errors.unknown'))
  }
}

async function close() {
  if (codes.value.length && !saved.value && !(await confirmDanger(t('adm.claim.closeUnsaved'), t('common.close')))) return
  codes.value = []
  emit('close')
}
</script>

<template>
  <el-dialog :model-value="true" :title="t('adm.claim.title')" width="min(720px, 94vw)" :close-on-click-modal="false" :close-on-press-escape="false" :before-close="close">
    <div v-if="!codes.length" class="stack">
      <p>{{ t('adm.claim.about', { n: devices.length }, devices.length) }}</p>
      <el-alert type="warning" show-icon :closable="false" :title="t('adm.claim.replaces')" />
      <el-alert v-if="skipped" type="info" show-icon :closable="false" :title="t('adm.claim.skipped', { n: skipped }, skipped)" />
      <el-form label-position="top" @submit.prevent="make">
        <el-form-item :label="t('adm.claim.lifetime')">
          <el-radio-group v-model="lifetime">
            <el-radio-button v-for="s in lifetimes" :key="s" :value="s">{{ s ? t('adm.claim.days', { n: s / 86400 }, s / 86400) : t('adm.claim.never') }}</el-radio-button>
          </el-radio-group>
        </el-form-item>
      </el-form>
      <el-alert v-if="problem" class="multiline" type="error" :closable="false" :title="problem" />
    </div>
    <div v-else class="stack">
      <el-alert type="warning" show-icon :closable="false" :title="t('adm.claim.once')" />
      <el-table :data="codes" max-height="360">
        <el-table-column :label="t('device.name')" min-width="140">
          <template #default="{ row }">{{ nameOf(row.device_id) }}<br /><span class="tiny muted mono">{{ row.device_key }}</span></template>
        </el-table-column>
        <el-table-column :label="t('adm.claim.code')" min-width="250">
          <template #default="{ row }">
            <code class="mono code">{{ row.code }}</code>
            <el-button link type="primary" @click="copy(row.code)">{{ t('common.copy') }}</el-button>
          </template>
        </el-table-column>
        <el-table-column :label="t('adm.claim.expires')" min-width="150">
          <template #default="{ row }">{{ expiry(row.expires_at) }}</template>
        </el-table-column>
      </el-table>
    </div>
    <template #footer>
      <template v-if="!codes.length">
        <el-button @click="close">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" :loading="busy" @click="make">{{ t('adm.claim.make') }}</el-button>
      </template>
      <template v-else>
        <el-button @click="download">{{ t('adm.claim.download') }}</el-button>
        <el-button @click="print">{{ t('adm.claim.print') }}</el-button>
        <el-button type="primary" @click="close">{{ t('common.close') }}</el-button>
      </template>
    </template>
  </el-dialog>
  <Teleport to="body">
    <table v-if="codes.length" class="print-sheet">
      <thead>
        <tr><th v-for="h in headings" :key="h">{{ h }}</th></tr>
      </thead>
      <tbody>
        <tr v-for="c in codes" :key="c.device_id">
          <td>{{ nameOf(c.device_id) }}</td>
          <td>{{ c.device_key }}</td>
          <td class="mono code">{{ c.code }}</td>
          <td>{{ expiry(c.expires_at) }}</td>
        </tr>
      </tbody>
    </table>
  </Teleport>
</template>

<style scoped>
p {
  margin: 0;
}
.code {
  font-size: 15px;
  letter-spacing: 0.04em;
  white-space: nowrap;
}
.multiline {
  white-space: pre-line;
}
</style>

<style>
.print-sheet {
  display: none;
}
@media print {
  body:has(> .print-sheet) > :not(.print-sheet) {
    display: none !important;
  }
  .print-sheet {
    display: table;
    width: 100%;
    border-collapse: collapse;
    color: #000;
    background: #fff;
  }
  .print-sheet th,
  .print-sheet td {
    padding: 8px 10px;
    border: 1px solid #999;
    text-align: left;
  }
}
</style>
