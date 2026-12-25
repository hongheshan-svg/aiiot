<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import AsyncState from '@/components/AsyncState.vue'
import QualityTag from '@/components/QualityTag.vue'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { formatValue } from '@/lib/values'
import { categoryKey } from '@/registry/categories'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const { t, locale } = useI18n()
const fmt = useFormat()

const { data, loading, error, reload } = useAsync(async () => {
  const [reports, groups, agents] = await Promise.all([
    api.devices.properties(props.device.id),
    api.devices.groups(),
    props.product.capabilities.includes('voice') ? api.agents.list() : Promise.resolve([]),
  ])
  return { reports, groups, agents }
})

const group = computed(() => data.value?.groups.find((g) => g.id === props.device.group_id)?.name)
const agent = computed(() => data.value?.agents.find((a) => a.id === (props.device.agent_id ?? props.product.default_agent_id))?.name)
const report = (id: string) => data.value?.reports.find((r) => r.property_id === id)
const bool = computed<[string, string]>(() => [t('common.on'), t('common.off')])
const voice = computed(() => props.product.capabilities.includes('voice'))
</script>

<template>
  <div class="grid grid-2">
    <section class="card">
      <div class="card-head"><h2>{{ t('overviewPanel.identity') }}</h2></div>
      <dl class="facts">
        <dt>{{ t('device.product') }}</dt>
        <dd><router-link :to="`/products/${product.id}`">{{ product.name }}</router-link></dd>
        <dt>{{ t('product.category') }}</dt>
        <dd>{{ t(`category.${categoryKey(product.category)}`) }}</dd>
        <dt>{{ t('device.serial') }}</dt>
        <dd class="mono">{{ device.serial_number || '—' }}</dd>
        <dt>{{ t('device.deviceKey') }}</dt>
        <dd class="mono">{{ device.device_key }}</dd>
        <template v-if="parent">
          <dt>{{ t('device.gateway') }}</dt>
          <dd><router-link :to="`/devices/${parent.id}`">{{ parent.name }}</router-link></dd>
          <dt>{{ t('device.busAddress') }}</dt>
          <dd class="num">{{ device.address }}</dd>
        </template>
        <template v-if="group">
          <dt>{{ t('device.group') }}</dt>
          <dd>{{ group }}</dd>
        </template>
        <template v-if="product.provisioning === 'activation_code'">
          <dt>{{ t('device.owner') }}</dt>
          <dd>{{ device.owner_label || t('device.unbound') }}</dd>
        </template>
        <template v-if="voice">
          <dt>{{ t('device.character') }}</dt>
          <dd>{{ agent ?? '—' }}</dd>
          <dt>{{ t('device.language') }}</dt>
          <dd>{{ device.language || '—' }}</dd>
        </template>
      </dl>
    </section>

    <section class="card">
      <div class="card-head"><h2>{{ t('overviewPanel.running') }}</h2></div>
      <dl class="facts">
        <dt>{{ t('device.lastSeen') }}</dt>
        <dd>{{ fmt.dateTime(device.last_seen_at) }}</dd>
        <dt>{{ t('device.activatedAt') }}</dt>
        <dd>{{ fmt.dateTime(device.activated_at) }}</dd>
        <template v-if="!parent">
          <dt>{{ t('device.firmware') }}</dt>
          <dd class="num">{{ device.firmware_version || '—' }}</dd>
          <dt>{{ t('device.board') }}</dt>
          <dd>{{ device.board_type || '—' }}</dd>
          <dt>{{ t('device.ip') }}</dt>
          <dd class="mono">{{ device.ip || '—' }}</dd>
        </template>
        <template v-if="device.child_count">
          <dt>{{ t('panels.subdevices') }}</dt>
          <dd>{{ t('common.units', { n: device.child_count }, device.child_count) }}</dd>
        </template>
      </dl>
    </section>
  </div>

  <section v-if="product.thing_model.properties.length" class="card latest">
    <div class="card-head"><h2>{{ t('overviewPanel.latest') }}</h2></div>
    <AsyncState :loading="loading" :error="error" :empty="!data?.reports.length" :empty-text="t('data.never')" @retry="reload">
      <div class="values">
        <div v-for="p in product.thing_model.properties.slice(0, 6)" :key="p.id" class="value">
          <span class="small muted">{{ p.name }}</span>
          <strong class="num">{{ formatValue(report(p.id), p, locale, bool) }}</strong>
          <QualityTag v-if="report(p.id) && report(p.id)!.quality !== 'good'" :quality="report(p.id)!.quality" />
        </div>
      </div>
    </AsyncState>
  </section>
</template>

<style scoped>
.latest {
  margin-top: var(--s-l);
}
.values {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(150px, 1fr));
  gap: var(--s-l);
}
.value {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
}
strong {
  font-size: 22px;
  line-height: 28px;
  color: var(--c-ink);
}
</style>
