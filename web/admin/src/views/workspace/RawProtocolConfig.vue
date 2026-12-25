<script setup lang="ts">
// The configuration the API stores is the adapter's own JSON: edited as such,
// and whatever the adapter refuses is listed field by field.
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Product } from '@/api/types'
import { errorDetails } from '@/lib/errors'
import { ElMessage } from 'element-plus'
import { useSession } from '@/stores/session'

const props = defineProps<{ product: Product; value: Record<string, unknown> }>()
const emit = defineEmits<{ saved: [] }>()
const { t } = useI18n()
const session = useSession()
const manage = computed(() => session.can('product.manage'))

const text = ref('')
watch(
  () => props.value,
  (value) => (text.value = JSON.stringify(value, null, 2)),
  { immediate: true },
)
const problem = ref('')
const saving = ref(false)

async function save() {
  problem.value = ''
  let parsed: unknown
  try {
    parsed = JSON.parse(text.value || '{}')
  } catch {
    parsed = null
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    problem.value = t('control.badJson')
    return
  }
  saving.value = true
  try {
    await api.products.update(props.product.id, { protocol_config: parsed as Record<string, unknown> })
    ElMessage.success(t('common.saved'))
    emit('saved')
  } catch (e) {
    problem.value = errorDetails(e)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="card">
    <div class="card-head"><h2>{{ t('protocol.raw') }}</h2></div>
    <p class="small muted">{{ t('protocol.rawNote') }}</p>
    <el-input v-model="text" type="textarea" class="mono" :autosize="{ minRows: 8, maxRows: 28 }" :readonly="!manage" :aria-label="t('protocol.raw')" />
    <el-alert v-if="problem" class="multiline problem" type="error" :closable="false" :title="problem" />
    <el-button v-if="manage" class="save" type="primary" :loading="saving" @click="save">{{ t('common.save') }}</el-button>
  </section>
</template>

<style scoped>
.problem,
.save {
  margin-top: var(--s-m);
}
</style>
