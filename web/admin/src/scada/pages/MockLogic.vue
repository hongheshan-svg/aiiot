<script setup lang="ts">
// The intended shape of logic orchestration. A picture only.
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const nodes = [
  { id: 'trigger', x: 20, y: 110 },
  { id: 'condition', x: 290, y: 110 },
  { id: 'actionClose', x: 580, y: 50 },
  { id: 'actionNotify', x: 580, y: 170 },
]
const wires = ['M 230 135 H 290', 'M 500 135 H 540 V 75 H 580', 'M 500 135 H 540 V 195 H 580']
</script>

<template>
  <section class="card stack">
    <div class="row"><h2>{{ t('scada.mock.logicTitle') }}</h2><el-tag type="warning">{{ t('scada.mock.badge') }}</el-tag></div>
    <p class="muted">{{ t('scada.mock.logicNote') }}</p>
    <div class="scroll">
      <div class="canvas">
        <svg width="810" height="250" aria-hidden="true"><path v-for="d in wires" :key="d" :d="d" /></svg>
        <div v-for="n in nodes" :key="n.id" class="node" :style="{ left: `${n.x}px`, top: `${n.y}px` }">{{ t(`scada.mock.${n.id}`) }}</div>
      </div>
    </div>
    <p class="small muted">{{ t('scada.mock.limit') }} · {{ t('scada.mock.dryRun') }}</p>
    <div><el-button disabled>{{ t('scada.mock.disabled') }}</el-button></div>
  </section>
</template>

<style scoped>
p {
  margin: 0;
}
.scroll {
  overflow-x: auto;
}
.canvas {
  position: relative;
  width: 810px;
  height: 250px;
  border: 1px dashed var(--c-hairline);
  border-radius: var(--r-banner);
}
svg {
  fill: none;
  stroke: var(--c-muted);
  stroke-width: 2;
}
.node {
  position: absolute;
  width: 210px;
  padding: var(--s-s) var(--s-m);
  border: 1.5px solid var(--c-muted);
  border-radius: 10px;
  background: var(--c-surface);
  color: var(--c-ink);
}
</style>
