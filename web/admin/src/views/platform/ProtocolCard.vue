<script setup lang="ts">
// How a device of this adapter connects, what it can carry and what it needs.
import { useI18n } from 'vue-i18n'
import type { ProtocolAdapter } from '@/api/types'

defineProps<{ adapter: ProtocolAdapter }>()
const { t } = useI18n()
</script>

<template>
  <section class="card">
    <div class="card-head">
      <h2>{{ t(`adapter.${adapter.id}.name`) }} <span class="mono muted">{{ adapter.id }}</span></h2>
      <el-tag :type="adapter.state === 'built' ? 'success' : 'warning'" disable-transitions>{{ t(`catalog.state.${adapter.state}`) }}</el-tag>
    </div>
    <p>{{ t(`adapter.${adapter.id}.text`) }}</p>
    <dl class="facts">
      <dt>{{ t('catalog.transports') }}</dt>
      <dd>{{ adapter.transports.map((x) => t(`transport.${x}`)).join(t('common.listSeparator')) }}</dd>
      <dt>{{ t('catalog.openedBy') }}</dt>
      <dd>{{ t(`catalog.openers.${adapter.opened_by}`) }}</dd>
      <dt>{{ t('catalog.media') }}</dt>
      <dd>{{ adapter.media.map((x) => t(`media.${x}`)).join(t('common.listSeparator')) || t('catalog.noMedia') }}</dd>
      <dt>{{ t('catalog.subDevices') }}</dt>
      <dd>{{ t(adapter.sub_devices ? 'catalog.yes' : 'catalog.no') }}</dd>
      <dt>{{ t('catalog.config') }}</dt>
      <dd>{{ adapter.config.map((x) => t(`catalog.configItems.${x}`)).join(t('common.listSeparator')) }}</dd>
    </dl>
    <slot />
  </section>
</template>

<style scoped>
section {
  display: flex;
  flex-direction: column;
}
p {
  margin-top: 0;
}
h2 .mono {
  font-weight: 400;
}
</style>
