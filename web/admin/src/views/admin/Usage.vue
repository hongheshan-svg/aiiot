<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import Denied from '@/components/Denied.vue'
import PageHeader from '@/components/PageHeader.vue'
import StatTile from '@/components/StatTile.vue'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import '@/i18n/admin'

const { t } = useI18n()
const fmt = useFormat()
const session = useSession()

const kinds = ['asr_seconds', 'tts_chars', 'llm_input_tokens', 'llm_output_tokens'] as const
/** Both ends, as calendar days; none means the server's last 30. */
const range = ref<[string, string] | null>(null)
const { data, loading, error, reload } = useAsync(() => api.admin.usage({ from: range.value?.[0], to: range.value?.[1] }))
watch(range, reload)

const total = (kind: string) => data.value?.totals.find((u) => u.kind === kind)?.quantity ?? 0
const platformShare = (kind: string) => data.value?.totals.find((u) => u.kind === kind)?.platform_quantity ?? 0
const rows = computed(() =>
  [...(data.value?.days ?? [])].reverse().map((d) => ({ day: d.day, ...Object.fromEntries(kinds.map((k) => [k, d.usage.find((u) => u.kind === k)?.quantity ?? 0])) }) as Record<string, string | number>),
)
const used = computed(() => !!data.value?.totals.some((u) => u.quantity))
</script>

<template>
  <PageHeader :title="t('nav.usage')" :subtitle="t('adm.usage.subtitle')">
    <el-date-picker
      v-model="range" type="daterange" value-format="YYYY-MM-DD" :start-placeholder="t('adm.usage.from')" :end-placeholder="t('adm.usage.to')"
      :aria-label="t('adm.usage.range')"
    />
  </PageHeader>
  <Denied v-if="!session.can('usage.read')" />
  <AsyncState v-else :loading="loading" :error="error" @retry="reload">
    <div v-if="data" class="stack">
      <p class="small muted">{{ t('adm.usage.zone', { zone: data.timezone }) }} · {{ data.from }} – {{ data.to }}</p>
      <div class="tiles">
        <StatTile v-for="k in kinds" :key="k" :label="t(`adm.usage.kinds.${k}`)" :value="fmt.number(total(k))" :note="platformShare(k) ? `${t('adm.usage.platform')} ${fmt.number(platformShare(k))}` : undefined" />
      </div>
      <section class="card">
        <div class="card-head"><h2>{{ t('adm.usage.chart') }}</h2></div>
        <p v-if="!used" class="muted">{{ t('adm.usage.empty') }}</p>
        <el-table v-else :data="rows" max-height="560">
          <el-table-column :label="t('adm.usage.day')" min-width="120" prop="day" />
          <el-table-column v-for="k in kinds" :key="k" :label="t(`adm.usage.kinds.${k}`)" min-width="150" align="right">
            <template #default="{ row }"><span class="num">{{ fmt.number(row[k]) }}</span></template>
          </el-table-column>
        </el-table>
      </section>
    </div>
  </AsyncState>
</template>

<style scoped>
.tiles {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(200px, 1fr));
  gap: var(--s-l);
}
</style>
