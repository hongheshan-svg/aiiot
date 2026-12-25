<script setup lang="ts">
// Not linked from anywhere: /scada-probe?nodes=2000&animated=300
import { onBeforeUnmount, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { probeFrame, probeScreen } from '../model/probe'
import PanZoom from '../runtime/PanZoom.vue'
import ScreenView from '../runtime/ScreenView.vue'
import { symbolOf } from '../symbols/library'

const { t } = useI18n()
const route = useRoute()
const nodes = Math.min(Number(route.query.nodes) || 2000, 5000)
const animated = Math.min(Number(route.query.animated ?? 300), nodes)
const doc = probeScreen(nodes, animated, symbolOf)
const devices = { r: 'd' }
let tick = 0
const frame = shallowRef(probeFrame(tick))
const timer = setInterval(() => {
  const started = performance.now()
  frame.value = probeFrame(++tick)
  // Read by the measuring script.
  queueMicrotask(() => queueMicrotask(() => ((window as unknown as { probeUpdates: number[] }).probeUpdates ??= []).push(performance.now() - started)))
}, 1000)
onBeforeUnmount(() => clearInterval(timer))
</script>

<template>
  <div class="probe">
    <p class="small muted">{{ t('scada.probe.title') }} · {{ t('scada.probe.note', { n: nodes, a: animated }) }}</p>
    <main>
      <PanZoom :width="doc.width" :height="doc.height">
        <ScreenView :document="doc" :frame="frame" :devices="devices" />
      </PanZoom>
    </main>
  </div>
</template>

<style scoped>
.probe {
  display: flex;
  flex-direction: column;
  height: 100vh;
}
p {
  margin: 4px 8px;
}
main {
  flex: 1;
  min-height: 0;
}
</style>
