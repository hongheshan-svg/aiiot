<script setup lang="ts">
// How a device of this adapter connects, what it can carry and what it needs.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ProtocolAdapter } from '@/api/types'

const props = defineProps<{ adapter: ProtocolAdapter }>()
const { t, te } = useI18n()
const RULES = ['checks_config', 'checks_thing_model', 'checks_addresses', 'fixed_key_format', 'describes_connection'] as const
const rules = computed(() => RULES.filter((r) => props.adapter.traits?.[r]))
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
    <dl v-else-if="adapter.traits" class="facts">
      <dt>{{ t('catalog.transports') }}</dt>
      <dd>{{ adapter.traits.transports?.map((x) => (te(`transport.${x}`) ? t(`transport.${x}`) : x)).join(t('common.listSeparator')) || '—' }}</dd>
      <dt>{{ t('catalog.subDevices') }}</dt>
      <dd>{{ t(adapter.traits.behind_gateway ? 'catalog.yes' : 'catalog.no') }}</dd>
      <dt>{{ t('catalog.config') }}</dt>
      <dd>{{ adapter.traits.config_kind === 'none' ? t('catalog.none') : te(`catalog.configKinds.${adapter.traits.config_kind}`) ? t(`catalog.configKinds.${adapter.traits.config_kind}`) : (adapter.traits.config_kind ?? '—') }}</dd>
      <dt>{{ t('catalog.rules') }}</dt>
      <dd>
        <span v-if="!rules.length">{{ t('catalog.none') }}</span>
        <span v-for="r in rules" :key="r" class="rule">{{ t(`catalog.rule.${r}`) }}</span>
      </dd>
    </dl>
    <slot />
  </section>
</template>

<style scoped>
.rule {
  display: block;
}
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
