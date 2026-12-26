<script setup lang="ts">
// A campaign in four steps: what, to whom, when and how, then one sentence that
// says it all before anything starts.
import { ElMessage } from 'element-plus'
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Campaign, Firmware, NewCampaign } from '@/api/firmware'
import { idempotencyKey } from '@/api/http/client'
import type { Product } from '@/api/types'
import { firmwareError } from '@/lib/firmware'
import { useSession } from '@/stores/session'

const props = defineProps<{ products: Product[]; library: Firmware[]; chosen: { productId: string; deviceIds: string[] } | null }>()
const emit = defineEmits<{ created: [campaign: Campaign]; close: [] }>()
const { t } = useI18n()
const session = useSession()

const released = computed(() => props.library.filter((f) => f.status === 'released'))
const form = reactive({
  product_id: props.chosen?.productId ?? released.value[0]?.product_id ?? props.products[0]?.id ?? '',
  firmware_id: '',
  target: (props.chosen ? 'devices' : 'percent') as NewCampaign['target'],
  percent: 5,
  device_ids: props.chosen?.deviceIds ?? ([] as string[]),
  reinstall: false,
  windowed: false,
  window_start: '02:00',
  window_end: '05:00',
  timezone: '',
  restart: false,
  failure_percent: 20,
  failure_minimum: 10,
  name: '',
})
const images = computed(() => released.value.filter((f) => f.product_id === form.product_id))
const image = computed(() => images.value.find((f) => f.id === form.firmware_id))
watch(images, (list) => (form.firmware_id = list.some((f) => f.id === form.firmware_id) ? form.firmware_id : (list[0]?.id ?? '')), { immediate: true })
watch(() => form.product_id, () => (form.device_ids = []))
const productName = computed(() => props.products.find((p) => p.id === form.product_id)?.name ?? '')

const found = ref<{ id: string; name: string }[]>([])
const searching = ref(false)
async function search(text: string) {
  searching.value = true
  try {
    const page = await api.devices.list({ product_id: form.product_id, search: text || undefined, limit: 30 })
    found.value = page.items.map((d) => ({ id: d.id, name: d.name }))
  } catch {
    found.value = []
  }
  searching.value = false
}
/** Devices picked in the list of devices are not all in the first page here. */
const names = reactive(new Map<string, string>())
for (const id of form.device_ids.slice(0, 100)) void api.devices.get(id).then((d) => names.set(id, d.name)).catch(() => {})
const options = computed(() => {
  const known = new Map(found.value.map((d) => [d.id, d.name]))
  return [...new Set([...form.device_ids, ...known.keys()])].map((id) => ({ id, name: known.get(id) ?? names.get(id) ?? id.slice(-8) }))
})
watch(found, (list) => list.forEach((d) => names.set(d.id, d.name)))
watch(() => [form.product_id, form.target], () => form.target === 'devices' && void search(''), { immediate: true })

const zones = Intl.supportedValuesOf('timeZone')
const tenantZone = computed(() => session.context?.tenant.timezone ?? 'UTC')

const step = ref(0)
/** How many devices the product has, which bounds what a campaign reaches. */
const total = ref(0)
const problem = ref('')
const busy = ref(false)
let attempt = ''
const ready = computed(() => !!image.value && (step.value !== 1 || form.target !== 'devices' || form.device_ids.length > 0))

async function next() {
  problem.value = ''
  if (step.value === 2) {
    try {
      total.value = (await api.devices.list({ product_id: form.product_id, status: 'active', limit: 1 })).total ?? 0
    } catch (e) {
      problem.value = firmwareError(e)
      return
    }
    // One key for what is about to be confirmed, kept when it is sent again.
    attempt = idempotencyKey()
  }
  step.value++
}

const summary = computed(() => {
  const n = form.target === 'devices' ? form.device_ids.length : total.value
  return t(`fw.campaign.summary.${form.target}`, {
    product: productName.value,
    version: image.value?.version ?? '',
    n,
    p: form.percent,
    k: Math.ceil((n * form.percent) / 100),
    when: form.windowed
      ? t('fw.campaign.between', { from: form.window_start, to: form.window_end, zone: form.timezone || tenantZone.value })
      : t('fw.campaign.anyTime'),
    restart: t(form.restart ? 'fw.campaign.restartNow' : 'fw.campaign.restartLater'),
    f: form.failure_percent,
    m: form.failure_minimum,
  })
})

let made: Campaign | null = null
async function create(start: boolean) {
  if (busy.value) return
  busy.value = true
  problem.value = ''
  try {
    made ??= await api.firmware.createCampaign({
      firmware_id: form.firmware_id,
      name: form.name.trim() || undefined,
      target: form.target,
      percent: form.target === 'percent' ? form.percent : undefined,
      device_ids: form.target === 'devices' ? form.device_ids : undefined,
      reinstall: form.reinstall,
      restart: form.restart,
      window_start: form.windowed ? form.window_start : undefined,
      window_end: form.windowed ? form.window_end : undefined,
      timezone: form.windowed && form.timezone ? form.timezone : undefined,
      failure_percent: form.failure_percent,
      failure_minimum: form.failure_minimum,
    }, attempt)
    if (start) made = await api.firmware.act(made.id, 'start')
    ElMessage.success(t(start ? 'fw.campaign.started' : 'fw.campaign.drafted'))
    emit('created', made)
  } catch (e) {
    problem.value = firmwareError(e)
  }
  busy.value = false
}
function close() {
  // Saved but not started: it is in the list, and can be opened from there.
  if (made) emit('created', made)
  else emit('close')
}
</script>

<template>
  <el-dialog :model-value="true" :title="t('fw.campaign.new')" width="min(680px, 94vw)" :close-on-click-modal="false" @close="close">
    <el-steps :active="step" finish-status="success" align-center class="steps">
      <el-step v-for="s in ['firmware', 'whom', 'how', 'confirm']" :key="s" :title="t(`fw.campaign.steps.${s}`)" />
    </el-steps>
    <el-form label-position="top" @submit.prevent>
      <template v-if="step === 0">
        <el-form-item :label="t('fw.product')">
          <el-select v-model="form.product_id" :aria-label="t('fw.product')">
            <el-option v-for="p in products" :key="p.id" :value="p.id" :label="p.name" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('fw.campaign.pickFirmware')">
          <el-select v-if="images.length" v-model="form.firmware_id" :aria-label="t('fw.campaign.pickFirmware')">
            <el-option v-for="f in images" :key="f.id" :value="f.id" :label="`${f.version} · ${f.board_type || t('fw.allBoards')} · ${f.component || t('fw.mainComponent')}`" />
          </el-select>
          <p v-else class="muted">{{ t('fw.campaign.noReleased') }}</p>
        </el-form-item>
      </template>

      <template v-else-if="step === 1">
        <el-form-item :label="t('fw.campaign.whom')">
          <el-radio-group v-model="form.target" :aria-label="t('fw.campaign.whom')">
            <el-radio v-for="o in ['percent', 'all', 'devices']" :key="o" :value="o">{{ t(`fw.campaign.target.${o}`) }}</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="form.target === 'percent'" :label="t('fw.campaign.percent')">
          <el-input-number v-model="form.percent" :min="1" :max="100" :aria-label="t('fw.campaign.percent')" />
          <p class="hint">{{ t('fw.campaign.startSmall') }}</p>
        </el-form-item>
        <el-form-item v-if="form.target === 'devices'" :label="t('fw.campaign.pickDevices')">
          <el-select
            v-model="form.device_ids" multiple filterable remote collapse-tags collapse-tags-tooltip :multiple-limit="1000" :remote-method="search" :loading="searching"
            :placeholder="t('fw.campaign.searchDevices')" :aria-label="t('fw.campaign.pickDevices')"
          >
            <el-option v-for="d in options" :key="d.id" :value="d.id" :label="d.name" />
          </el-select>
          <p class="hint">{{ t('fw.campaign.listed', { n: form.device_ids.length }) }}</p>
        </el-form-item>
        <el-form-item>
          <el-checkbox v-model="form.reinstall">{{ t('fw.campaign.reinstall') }}</el-checkbox>
        </el-form-item>
        <el-alert v-if="form.reinstall" type="error" show-icon :closable="false" :title="t('fw.campaign.reinstallWarning')" />
      </template>

      <template v-else-if="step === 2">
        <el-form-item>
          <el-checkbox v-model="form.windowed">{{ t('fw.campaign.window') }}</el-checkbox>
        </el-form-item>
        <div v-if="form.windowed" class="row wrap">
          <el-form-item :label="t('fw.campaign.from')">
            <el-time-select v-model="form.window_start" start="00:00" end="23:30" step="00:30" :clearable="false" :aria-label="t('fw.campaign.from')" />
          </el-form-item>
          <el-form-item :label="t('fw.campaign.to')">
            <el-time-select v-model="form.window_end" start="00:00" end="23:30" step="00:30" :clearable="false" :aria-label="t('fw.campaign.to')" />
          </el-form-item>
          <el-form-item :label="t('fw.campaign.timezone')" class="zone">
            <el-select v-model="form.timezone" filterable clearable :placeholder="t('fw.campaign.tenantZone', { zone: tenantZone })" :aria-label="t('fw.campaign.timezone')">
              <el-option v-for="z in zones" :key="z" :value="z" :label="z" />
            </el-select>
          </el-form-item>
        </div>
        <el-form-item>
          <el-checkbox v-model="form.restart">{{ t('fw.campaign.restart') }}</el-checkbox>
          <p class="hint">{{ t('fw.campaign.restartHint') }}</p>
        </el-form-item>
        <div class="row wrap rule">
          <span>{{ t('fw.campaign.pauseRule') }}</span>
          <el-input-number v-model="form.failure_percent" :min="0" :max="100" :aria-label="t('fw.campaign.pauseRule')" />
          <span>{{ t('fw.campaign.pauseAfter') }}</span>
          <el-input-number v-model="form.failure_minimum" :min="1" :aria-label="t('fw.campaign.pauseEnd')" />
          <span>{{ t('fw.campaign.pauseEnd') }}</span>
        </div>
        <el-form-item :label="t('fw.campaign.name')">
          <el-input v-model="form.name" maxlength="200" :placeholder="t('fw.campaign.nameHint')" :aria-label="t('fw.campaign.name')" />
        </el-form-item>
      </template>

      <div v-else class="stack">
        <p class="summary">{{ summary }}</p>
        <el-alert v-if="form.reinstall" type="error" show-icon :closable="false" :title="t('fw.campaign.reinstallWarning')" />
        <el-alert type="info" show-icon :closable="false" :title="t('fw.campaign.noFinish')" />
      </div>
    </el-form>
    <el-alert v-if="problem" class="multiline problem" type="error" :closable="false" :title="problem" />
    <template #footer>
      <el-button @click="close">{{ t('common.cancel') }}</el-button>
      <el-button v-if="step > 0 && !made" :disabled="busy" @click="step--">{{ t('fw.campaign.back') }}</el-button>
      <el-button v-if="step < 3" type="primary" :disabled="!ready" @click="next">{{ t('fw.campaign.next') }}</el-button>
      <template v-else>
        <el-button v-if="!made" :disabled="busy" @click="create(false)">{{ t('fw.campaign.draft') }}</el-button>
        <el-button type="primary" :loading="busy" @click="create(true)">{{ t('fw.campaign.create') }}</el-button>
      </template>
    </template>
  </el-dialog>
</template>

<style scoped>
.steps {
  margin-bottom: var(--s-l);
}
.wrap {
  flex-wrap: wrap;
  align-items: center;
}
.rule {
  margin-bottom: var(--s-l);
}
.zone {
  flex: 1;
  min-width: 200px;
}
.hint {
  width: 100%;
  margin: 4px 0 0;
  font-size: 12px;
  line-height: 1.5;
  color: var(--c-secondary);
}
.summary {
  margin: 0;
  font-size: 16px;
  line-height: 1.6;
}
.problem {
  margin-top: var(--s-m);
}
</style>
