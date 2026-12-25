<script setup lang="ts">
// A small drawing of the gateway, its bus and what hangs on it.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AppIcon from '@/components/AppIcon.vue'
import LineBadge from '@/components/LineBadge.vue'
import OnlineMark from '@/components/OnlineMark.vue'
import { devicePath } from '@/lib/paths'
import { useCurrentLine } from '@/lib/lines'
import { useFormat } from '@/lib/format'
import type { HeaderProps, ListRow } from '../types'
import { readings } from './readings'
import SignalBars from './SignalBars.vue'

const props = defineProps<HeaderProps>()
const { t, locale } = useI18n()
const fmt = useFormat()
const line = useCurrentLine()

const values = computed(() => props.summary?.values ?? {})
const link = computed(() => (props.product.protocol_config?.kind === 'link' ? props.product.protocol_config.link : null))
const number = (id: string) => {
  const v = values.value[id]?.value
  return typeof v === 'number' ? fmt.number(v) : '—'
}

function state(row: ListRow): { key: 'ok' | 'silent' | 'offline' | 'alarm' | 'unknown'; icon: string } {
  if (!props.device.online) return { key: 'offline', icon: 'wifi' }
  if (row.device?.answering === false) return { key: 'silent', icon: 'alert' }
  if (row.summary?.active_alarms) return { key: 'alarm', icon: 'bell' }
  if (row.device?.answering !== true) return { key: 'unknown', icon: 'info' }
  return { key: 'ok', icon: 'shield' }
}
const live = (row: ListRow) => readings(row.product!, row.summary, locale.value, [t('common.on'), t('common.off')], 2)
</script>

<template>
  <section class="card">
    <div class="card-head row">
      <h2>{{ t('ws.industrial.gateway.topology') }}</h2>
      <span class="small muted">{{ t('ws.industrial.gateway.answering', { n: summary?.instruments_answering ?? 0, total: summary?.instruments_total ?? 0 }) }}</span>
    </div>
    <div class="topology">
      <div class="gateway" :class="{ off: !device.online }">
        <div class="row">
          <LineBadge icon="wifi" tone="orange" :size="38" />
          <OnlineMark :device="device" />
        </div>
        <dl>
          <template v-if="values.rsrp">
            <dt>{{ t('ws.industrial.gateway.signal') }}</dt>
            <dd><SignalBars :value="values.rsrp.value" /></dd>
          </template>
          <template v-if="values.sim_traffic">
            <dt>{{ t('ws.industrial.gateway.traffic') }}</dt>
            <dd class="num">{{ number('sim_traffic') }} MB</dd>
          </template>
          <template v-if="values.cpu_temp">
            <dt>{{ t('ws.industrial.gateway.temperature') }}</dt>
            <dd class="num">{{ number('cpu_temp') }} ℃</dd>
          </template>
        </dl>
      </div>
      <div class="stem" aria-hidden="true" />
      <div class="bus">
        <span class="tiny muted bus-name">{{ link ? t('ws.industrial.gateway.bus', { baud: `${link.baud_rate} ${link.data_format}` }) : t('panels.subdevices') }}</span>
        <p v-if="!children.length" class="muted">{{ t('ws.industrial.gateway.none') }}</p>
        <ul>
          <li v-for="row in children" :key="row.id">
            <component
              :is="line && !preview ? 'router-link' : 'div'"
              :to="line && !preview ? devicePath(line.id, row.id) : undefined"
              class="node"
              :class="state(row).key"
              :title="row.device!.name"
            >
              <span class="head">
                <span class="address num">{{ row.device!.address }}</span>
                <span class="ellipsis">{{ row.device!.name }}</span>
              </span>
              <span v-for="r in live(row)" :key="r.id" class="value">
                <span class="tiny muted ellipsis">{{ r.name }}</span>
                <span class="num" :class="r.report?.quality">{{ r.text }}</span>
              </span>
              <span class="flag tiny"><AppIcon :name="state(row).icon" :size="12" />{{ t(`ws.industrial.gateway.${state(row).key}`) }}</span>
            </component>
          </li>
        </ul>
      </div>
    </div>
  </section>
</template>

<style scoped>
.card-head.row {
  justify-content: space-between;
}
.topology {
  display: flex;
  align-items: stretch;
}
.gateway {
  flex: none;
  align-self: flex-start;
  width: 196px;
  padding: var(--s-m);
  border: 2px solid var(--c-ink);
  border-radius: 14px;
}
.gateway.off {
  border-style: dashed;
  border-color: var(--c-alert-text);
}
.gateway dl {
  margin: var(--s-s) 0 0;
}
.gateway dt {
  font-size: 12px;
  color: var(--c-secondary);
}
.gateway dd {
  margin: 0 0 var(--s-xxs);
  color: var(--c-ink);
}
.stem {
  width: 28px;
  height: 2px;
  margin-top: 40px;
  background: var(--c-ink);
}
.bus {
  flex: 1;
  min-width: 0;
  padding-left: var(--s-m);
  border-left: 3px solid var(--c-ink);
}
ul {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: var(--s-m);
  margin: var(--s-xs) 0 0;
  padding: 0;
  list-style: none;
}
li {
  position: relative;
  min-width: 0;
}
/* The drop from the bus to each instrument. */
li::before {
  content: '';
  position: absolute;
  top: 18px;
  left: -12px;
  width: 12px;
  height: 2px;
  background: var(--c-faint);
}
.node {
  display: flex;
  flex-direction: column;
  gap: 2px;
  height: 100%;
  padding: var(--s-xs) var(--s-s);
  border: 1px solid var(--c-hairline);
  border-radius: 10px;
  color: var(--c-ink);
  text-decoration: none;
}
.head {
  display: flex;
  gap: 6px;
  font-weight: 600;
}
.address {
  flex: none;
  min-width: 18px;
  border-radius: 4px;
  background: var(--c-round-off);
  text-align: center;
}
.value {
  display: flex;
  justify-content: space-between;
  gap: var(--s-xs);
}
.value .num {
  white-space: nowrap;
}
.flag {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  margin-top: auto;
  color: var(--c-success);
}
.node.silent,
.node.alarm {
  border-color: var(--c-warning);
  background: var(--c-warning-tint);
}
.silent .flag,
.alarm .flag {
  color: var(--c-warning);
}
.node.unknown,
.node.offline {
  border-style: dashed;
}
.unknown .flag,
.offline .flag {
  color: var(--c-secondary);
}
.bad {
  color: var(--c-alert-text);
}
.uncertain {
  color: var(--c-warning);
}
@media (max-width: 1180px) {
  .topology {
    flex-direction: column;
  }
  .gateway {
    width: auto;
  }
  .gateway dl {
    display: flex;
    flex-wrap: wrap;
    gap: 0 var(--s-l);
  }
  .gateway dd {
    margin-left: calc(-1 * var(--s-s));
  }
  .stem {
    width: 2px;
    height: 16px;
    margin: 0 0 0 30px;
  }
}
</style>
