<script setup lang="ts">
// How a device of this adapter connects, what it can carry and what it needs.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ProtocolAdapter } from '@/api/types'

const props = defineProps<{ adapter: ProtocolAdapter }>()
const { t, te } = useI18n()
const name = computed(() => (te(`adapter.${props.adapter.id}.name`) ? t(`adapter.${props.adapter.id}.name`) : (props.adapter.name ?? props.adapter.id)))
</script>

<template>
  <section class="card">
    <div class="card-head">
      <h2>{{ name }} <span class="mono muted">{{ adapter.id }}</span></h2>
      <el-tag v-if="adapter.details" :type="adapter.details.state === 'built' ? 'success' : 'warning'" disable-transitions>{{ t(`catalog.state.${adapter.details.state}`) }}</el-tag>
    </div>
    <p v-if="te(`adapter.${adapter.id}.text`)">{{ t(`adapter.${adapter.id}.text`) }}</p>
    <dl v-if="adapter.details" class="facts">
      <dt>{{ t('catalog.transports') }}</dt>
      <dd>{{ adapter.details.transports.map((x) => t(`transport.${x}`)).join(t('common.listSeparator')) }}</dd>
      <dt>{{ t('catalog.openedBy') }}</dt>
      <dd>{{ t(`catalog.openers.${adapter.details.opened_by}`) }}</dd>
      <dt>{{ t('catalog.media') }}</dt>
      <dd>{{ adapter.details.media.map((x) => t(`media.${x}`)).join(t('common.listSeparator')) || t('catalog.noMedia') }}</dd>
      <dt>{{ t('catalog.subDevices') }}</dt>
      <dd>{{ t(adapter.details.sub_devices ? 'catalog.yes' : 'catalog.no') }}</dd>
      <dt>{{ t('catalog.config') }}</dt>
      <dd>{{ adapter.details.config.map((x) => t(`catalog.configItems.${x}`)).join(t('common.listSeparator')) }}</dd>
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
