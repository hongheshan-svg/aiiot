<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { Product } from '@/api/types'
import AsyncState from '@/components/AsyncState.vue'
import StatTile from '@/components/StatTile.vue'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import ExportDialog from './ExportDialog.vue'

const props = defineProps<{ product: Product }>()
const { t } = useI18n()
const fmt = useFormat()
const session = useSession()
const may = computed(() => session.can('wake_recording.export'))
const { data, loading, error, reload } = useAsync(() => api.wake.recordingCounts(props.product.id))
const exporting = ref(false)
</script>

<template>
  <AsyncState :loading="loading && !data" :error="error" :class="{ card: !data }" @retry="reload">
    <div v-if="data" class="stack">
      <el-alert v-if="!data.consenting_devices && !data.recordings" type="info" show-icon :closable="false" :title="t('wk.rec.nothing')" />
      <div class="tiles">
        <StatTile :label="t('wk.rec.consenting')" :value="fmt.number(data.consenting_devices)" />
        <StatTile :label="t('wk.rec.recordings')" :value="fmt.number(data.recordings)" />
        <StatTile :label="t('wk.rec.size')" :value="data.bytes ? fmt.bytes(data.bytes) : '0'" />
      </div>
      <section class="card">
        <p>{{ t('wk.rec.howLong') }}</p>
        <el-button v-if="may" type="primary" :disabled="!data.recordings" @click="exporting = true">{{ t('wk.rec.export') }}</el-button>
        <p v-else class="muted">{{ t('wk.rec.needGrant') }}</p>
      </section>
      <ExportDialog v-if="exporting" :product="product" :total="data.recordings" @close="exporting = false" />
    </div>
  </AsyncState>
</template>

<style scoped>
.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: var(--s-m);
}
</style>
