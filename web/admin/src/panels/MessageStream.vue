<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { api } from '@/api'
import type { DeviceMessage, MessageKind } from '@/api/types'
import { errorText } from '@/lib/errors'
import { useFormat } from '@/lib/format'
import { createMessageStream, exportText, filterRows, type MessageFilter } from '@/lib/messageStream'
import { useSession } from '@/stores/session'
import '@/i18n/stream'

const props = defineProps<{ deviceId: string; deviceKey: string }>()
const { t, locale } = useI18n()
const fmt = useFormat()
const session = useSession()
const allowed = computed(() => session.can('device.debug'))

const stream = createMessageStream((on, signal) => api.devices.watch(props.deviceId, on, signal))
const { state, content, withheld, included, limited, online, expiresAt, ended, error, rows, frozen, held } = stream
onBeforeUnmount(stream.stop)

const running = computed(() => ['connecting', 'watching', 'retrying'].includes(state.value))
const filter = reactive<MessageFilter>({ direction: '', kinds: [], search: '' })
const shown = computed(() => filterRows(frozen.value ?? rows.value, filter))
const kinds: MessageKind[] = ['check_in', 'activation', 'connect', 'disconnect', 'hello', 'listen', 'text', 'tool', 'property', 'command', 'result', 'firmware', 'presence', 'control', 'audio', 'frame', 'error']

// The newest is at the bottom and stays in sight while the reader is there.
const list = ref<HTMLElement>()
watch(shown, async () => {
  const el = list.value
  if (!el || el.scrollHeight - el.scrollTop - el.clientHeight > 40) return
  await nextTick()
  el.scrollTop = el.scrollHeight
})

const opened = ref<DeviceMessage>()

const time = (at: string) =>
  new Intl.DateTimeFormat(locale.value, { hour: '2-digit', minute: '2-digit', second: '2-digit', fractionalSecondDigits: 3, hourCycle: 'h23' }).format(new Date(at))

function summary(m: DeviceMessage): string {
  if (m.audio) {
    return t('msg.sound', { seconds: fmt.number(m.audio.duration_ms / 1000), frames: m.audio.frames, size: t('msg.bytes', { n: fmt.number(m.audio.bytes) }) })
  }
  const body = m.body === undefined ? '' : typeof m.body === 'string' ? m.body : JSON.stringify(m.body)
  return [m.hex, body].filter(Boolean).join('  ')
}

const exporting = ref(false)
function download() {
  const blob = new Blob([exportText(shown.value, t('msg.exportHeader'), included.value)], { type: 'application/json' })
  const link = document.createElement('a')
  link.href = URL.createObjectURL(blob)
  link.download = `messages-${props.deviceKey.replace(/[^\w.-]+/g, '-')}.json`
  link.click()
  URL.revokeObjectURL(link.href)
  exporting.value = false
}
</script>

<template>
  <section class="card">
    <div class="card-head row">
      <h2>{{ t('msg.title') }}</h2>
      <div v-if="allowed" class="row">
        <span class="status small" :class="state" role="status">
          <span class="dot" aria-hidden="true" />{{ t(`msg.${state === 'ended' ? 'over' : state}`) }}
        </span>
        <el-button v-if="running" type="danger" plain @click="stream.stop">{{ t('msg.stop') }}</el-button>
        <el-button v-else type="primary" @click="stream.start">{{ t('msg.start') }}</el-button>
      </div>
    </div>

    <el-alert v-if="!allowed" type="info" :title="t('msg.denied')" :closable="false" show-icon />
    <template v-else>
      <p class="small muted">
        {{ t('msg.about') }}
        <template v-if="state === 'watching'">
          {{ t(content ? 'msg.recordedContent' : 'msg.recorded') }} {{ t('msg.until', { time: fmt.time(expiresAt) }) }}
        </template>
      </p>
      <el-alert v-if="state === 'watching' && !content" class="notice" type="info" :title="t(withheld ? 'msg.ownerDisabled' : 'msg.hidden')" :closable="false" show-icon />
      <el-alert v-if="limited" class="notice" type="warning" :title="t('msg.notCaptured')" :closable="false" show-icon />
      <el-alert v-if="state === 'watching' && online === false" class="notice" type="info" :title="t('msg.offline')" :closable="false" show-icon />
      <el-alert v-if="state === 'ended' && ended" class="notice" type="warning" :title="t(`msg.ended.${ended}`)" :closable="false" show-icon />
      <el-alert v-if="error && state !== 'watching'" class="notice" type="error" :title="errorText(error)" :closable="false" show-icon />

      <div class="row tools">
        <el-select v-model="filter.direction" :empty-values="[null, undefined]" class="select" :aria-label="t('msg.direction')">
          <el-option value="" :label="t('msg.anyDirection')" />
          <el-option value="up" :label="t('msg.up')" />
          <el-option value="down" :label="t('msg.down')" />
        </el-select>
        <el-select v-model="filter.kinds" class="select" multiple collapse-tags clearable :placeholder="t('msg.kindFilter')" :aria-label="t('msg.kindFilter')">
          <el-option v-for="k in kinds" :key="k" :value="k" :label="t(`msg.kinds.${k}`)" />
        </el-select>
        <el-input v-model="filter.search" class="select" clearable :placeholder="t('msg.search')" :aria-label="t('msg.search')" />
        <span class="spacer" />
        <span v-if="frozen" class="small muted num">{{ t('msg.held', { n: held }) }}</span>
        <el-button :disabled="!rows.length && !frozen" @click="stream.pause(!frozen)">{{ t(frozen ? 'msg.resume' : 'msg.pause') }}</el-button>
        <el-button :disabled="!rows.length" @click="stream.clear">{{ t('msg.clear') }}</el-button>
        <el-button :disabled="!shown.length" @click="exporting = true">{{ t('msg.export') }}</el-button>
      </div>

      <ul v-if="shown.length" ref="list" class="stream" aria-live="off">
        <li v-for="r in shown" :key="r.id">
          <p v-if="r.skipped" class="gap small">{{ t('msg.skipped', { n: r.skipped }) }}</p>
          <button v-else type="button" class="entry" :class="r.message.kind" @click="opened = r.message">
            <span class="tiny muted num at">{{ time(r.message.at) }}</span>
            <span class="way" :class="r.message.direction" :title="r.message.direction ? t(`msg.${r.message.direction}`) : ''">
              {{ r.message.direction === 'up' ? '↑' : r.message.direction === 'down' ? '↓' : '·' }}
              <span class="sr-only">{{ r.message.direction ? t(`msg.${r.message.direction}`) : '' }}</span>
            </span>
            <span class="what">
              <el-tag size="small" :type="r.message.kind === 'error' ? 'danger' : 'info'" disable-transitions>{{ t(`msg.kinds.${r.message.kind}`) }}</el-tag>
              <strong v-if="r.message.name && !r.message.audio" class="small">{{ r.message.name }}</strong>
              <span v-if="r.message.sub" class="tiny muted">{{ t('msg.sub', { address: r.message.sub }) }}</span>
            </span>
            <code class="mono text">{{ summary(r.message) }}</code>
          </button>
        </li>
      </ul>
      <p v-else class="empty muted small">{{ t(rows.length ? 'msg.noMatch' : 'msg.empty') }}</p>
    </template>

    <el-dialog :model-value="!!opened" :title="t('msg.detail')" width="min(720px, 94vw)" @close="opened = undefined">
      <template v-if="opened">
        <dl class="facts">
          <dt>{{ t('msg.time') }}</dt>
          <dd class="num">{{ opened.at }}</dd>
          <dt>{{ t('msg.kind') }}</dt>
          <dd>{{ t(`msg.kinds.${opened.kind}`) }}</dd>
          <template v-if="opened.name">
            <dt>{{ t('msg.name') }}</dt>
            <dd class="wrap-any">{{ opened.name }}</dd>
          </template>
          <template v-if="opened.direction">
            <dt>{{ t('msg.direction') }}</dt>
            <dd>{{ t(`msg.${opened.direction}`) }}</dd>
          </template>
          <template v-if="opened.transport">
            <dt>{{ t('msg.transport') }}</dt>
            <dd>{{ opened.transport }}</dd>
          </template>
          <template v-if="opened.size">
            <dt>{{ t('msg.size') }}</dt>
            <dd class="num">{{ t('msg.bytes', { n: fmt.number(opened.size) }) }}</dd>
          </template>
        </dl>
        <p v-if="opened.audio" class="small">{{ summary(opened) }}</p>
        <template v-if="opened.hex">
          <h3 class="small">{{ t('msg.hex') }}</h3>
          <pre class="mono">{{ opened.hex.replace(/(..)(?=.)/g, '$1 ') }}</pre>
        </template>
        <template v-if="opened.body !== undefined">
          <h3 class="small">{{ t('msg.body') }}</h3>
          <pre class="mono">{{ JSON.stringify(opened.body, null, 2) }}</pre>
        </template>
      </template>
    </el-dialog>

    <el-dialog v-model="exporting" :title="t('msg.exportTitle')" width="min(460px, 94vw)">
      <p>{{ t('msg.exportNote', { n: shown.length }) }}</p>
      <p v-if="included">{{ t('msg.exportContent') }}</p>
      <template #footer>
        <el-button @click="exporting = false">{{ t('common.cancel') }}</el-button>
        <el-button type="primary" @click="download">{{ t('msg.export') }}</el-button>
      </template>
    </el-dialog>
  </section>
</template>

<style scoped>
.status {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--c-muted);
}
.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: currentcolor;
}
.status.watching {
  color: var(--el-color-danger);
  font-weight: 600;
}
.status.watching .dot {
  animation: blink 1.4s ease-in-out infinite;
}
@keyframes blink {
  50% {
    opacity: 0.25;
  }
}
@media (prefers-reduced-motion: reduce) {
  .status.watching .dot {
    animation: none;
  }
}
.notice {
  margin-bottom: var(--s-s);
}
.tools {
  flex-wrap: wrap;
  margin-bottom: var(--s-s);
}
.tools .el-button + .el-button {
  margin-left: 0;
}
h3 {
  margin: var(--s-m) 0 var(--s-xs);
}
.select {
  width: 180px;
}
.stream {
  height: min(56vh, 560px);
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}
.entry {
  display: grid;
  grid-template-columns: 92px 16px minmax(130px, 260px) minmax(0, 1fr);
  gap: var(--s-s);
  align-items: center;
  width: 100%;
  padding: 6px 4px;
  border: 0;
  border-bottom: 1px solid var(--c-hairline);
  background: none;
  color: var(--c-ink);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.entry:hover {
  background: var(--c-round-off);
}
.way {
  font-weight: 700;
}
.way.up {
  color: var(--el-color-success);
}
.way.down {
  color: var(--el-color-primary);
}
.what {
  display: flex;
  flex-wrap: wrap;
  gap: 4px var(--s-s);
  align-items: center;
  min-width: 0;
  overflow-wrap: anywhere;
}
.what > * {
  min-width: 0;
}
.text {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.gap {
  margin: 0;
  padding: 6px;
  color: var(--el-color-warning);
  text-align: center;
}
.empty {
  padding: var(--s-l) 0;
  text-align: center;
}
.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
}
pre {
  max-height: 40vh;
  padding: var(--s-m);
  overflow: auto;
  border-radius: var(--r-banner);
  background: var(--c-round-off);
  color: var(--c-ink);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
@media (max-width: 720px) {
  .entry {
    grid-template-columns: 92px 16px minmax(0, 1fr);
  }
  .text {
    grid-column: 1 / -1;
  }
  .select {
    width: 100%;
  }
}
</style>
