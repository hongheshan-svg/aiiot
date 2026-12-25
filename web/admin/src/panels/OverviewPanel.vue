<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import { useFormat } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import { useCurrentLine, useLineWords } from '@/lib/lines'
import { devicePath, productPath } from '@/lib/paths'
import type { PanelProps } from './props'

const props = defineProps<PanelProps>()
const { t } = useI18n()
const fmt = useFormat()

const words = useLineWords()
const line = useCurrentLine()
const { data } = useAsync(async () => {
  const [groups, agents] = await Promise.all([
    api.devices.groups(),
    props.product.capabilities.includes('voice') && api.features.agents ? api.agents.list() : Promise.resolve([]),
  ])
  return { groups, agents }
})

const group = computed(() => data.value?.groups.find((g) => g.id === props.device.group_id)?.name)
const agent = computed(() => data.value?.agents.find((a) => a.id === (props.device.agent_id ?? props.product.default_agent_id))?.name)
const voice = computed(() => props.product.capabilities.includes('voice'))
</script>

<template>
  <div class="grid grid-2">
    <section class="card">
      <div class="card-head"><h2>{{ t('overviewPanel.identity') }}</h2></div>
      <dl class="facts">
        <dt>{{ t('device.product') }}</dt>
        <dd><router-link :to="productPath(line?.id ?? '', product.id)">{{ product.name }}</router-link></dd>
        <dt>{{ t('product.category') }}</dt>
        <dd>{{ line ? words.category(line, product.category) : product.category }}</dd>
        <dt>{{ t('device.serial') }}</dt>
        <dd class="mono">{{ device.serial_number || '—' }}</dd>
        <dt>{{ t('device.deviceKey') }}</dt>
        <dd class="mono">{{ device.device_key }}</dd>
        <template v-if="parent">
          <dt>{{ t('device.gateway') }}</dt>
          <dd><router-link :to="devicePath(line?.id ?? '', parent.id)">{{ parent.name }}</router-link></dd>
          <dt>{{ t('device.busAddress') }}</dt>
          <dd class="num">{{ device.address }}</dd>
        </template>
        <template v-if="group">
          <dt>{{ t('device.group') }}</dt>
          <dd>{{ group }}</dd>
        </template>
        <template v-if="product.provisioning === 'activation_code' && api.features.ownership">
          <dt>{{ t('device.owner') }}</dt>
          <dd>{{ device.owner_label || t('device.unbound') }}</dd>
        </template>
        <template v-if="voice">
          <template v-if="api.features.agents">
            <dt>{{ t('device.character') }}</dt>
            <dd>{{ agent ?? '—' }}</dd>
          </template>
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
</template>
