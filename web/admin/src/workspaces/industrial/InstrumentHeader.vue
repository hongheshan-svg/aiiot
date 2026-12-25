<script setup lang="ts">
import { ElMessage } from 'element-plus'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import AppIcon from '@/components/AppIcon.vue'
import KeyReadings from '@/components/KeyReadings.vue'
import { keyProperties, mainSwitch } from '@/derive/model'
import { act, confirmDanger } from '@/lib/actions'
import { useFormat } from '@/lib/format'
import type { HeaderProps } from '../types'

const props = defineProps<HeaderProps>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const fmt = useFormat()

const shown = computed(() => keyProperties(props.product).filter((p) => p.widget !== 'switch'))
const relay = computed(() => mainSwitch(props.product))
const closed = computed(() => (relay.value ? props.summary?.values[relay.value.id]?.value : null))
const alarm = computed(() => ({ count: props.summary?.active_alarms ?? 0, level: props.summary?.alarm_level }))
const age = computed(() => Object.values(props.summary?.values ?? {})[0]?.device_time ?? null)

/** Guarded: it moves real electricity. */
async function flip() {
  const next = !closed.value
  const action = t(next ? 'ws.industrial.instrument.close' : 'ws.industrial.instrument.trip')
  if (!(await confirmDanger(t('ws.industrial.instrument.confirmSwitch', { action, device: props.device.name }), action))) return
  let queued = false
  if (await act(async () => (queued = (await api.devices.setProperty(props.device.id, relay.value!.id, String(next))).state === 'queued'))) {
    ElMessage.success(t(queued ? 'control.queued' : 'control.done'))
    emit('changed')
  }
}
</script>

<template>
  <div class="instrument" :class="{ plain: !relay }">
    <section class="card">
      <div class="card-head row">
        <span class="small muted">{{ t('ws.industrial.instrument.behind', { gateway: parent?.name ?? '—', address: device.address }) }}</span>
        <span class="small muted">{{ fmt.relative(age) }}</span>
      </div>
      <p v-if="!Object.keys(summary?.values ?? {}).length" class="muted">{{ t('ws.industrial.instrument.noReadings') }}</p>
      <KeyReadings v-else :properties="shown" :values="summary!.values" />
    </section>
    <div class="side">
      <section v-if="relay" class="card switch">
        <span class="small muted">{{ t('ws.industrial.instrument.switch') }} · {{ relay.name }}</span>
        <strong :class="{ closed: closed === true }">
          <AppIcon name="power" :size="22" />
          {{ closed === true ? t('ws.industrial.instrument.closed') : closed === false ? t('ws.industrial.instrument.open') : '—' }}
        </strong>
        <el-button type="danger" plain :disabled="preview || device.status !== 'active'" @click="flip">
          {{ t(closed ? 'ws.industrial.instrument.trip' : 'ws.industrial.instrument.close') }}
        </el-button>
      </section>
      <section class="card alarm" :class="alarm.level ?? 'none'">
        <span class="small muted">{{ t('ws.industrial.instrument.alarm') }}</span>
        <strong>
          <AppIcon :name="alarm.count ? 'bell' : 'shield'" :size="20" />
          {{ alarm.count ? `${t(`alarm.${alarm.level}`)} × ${alarm.count}` : t('ws.industrial.instrument.noAlarm') }}
        </strong>
      </section>
    </div>
  </div>
</template>

<style scoped>
.instrument {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 240px;
  gap: var(--s-l);
}
.card-head.row {
  justify-content: space-between;
}
.side {
  display: flex;
  flex-direction: column;
  gap: var(--s-l);
}
.side .card {
  display: flex;
  flex: 1;
  flex-direction: column;
  align-items: flex-start;
  justify-content: center;
  gap: var(--s-xs);
  padding: var(--s-l);
}
strong {
  display: inline-flex;
  align-items: center;
  gap: var(--s-xs);
  font-size: 18px;
  color: var(--c-ink);
}
.switch strong.closed {
  color: var(--c-success);
}
.alarm.none strong {
  color: var(--c-success);
}
.alarm.warning {
  background: var(--c-warning-tint);
}
.alarm.critical {
  background: var(--c-alert-tint);
}
</style>
