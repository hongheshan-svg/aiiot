<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { SymbolDef } from '../model/types'
import { drawNode, symbols } from '../symbols/library'
import { renderShapes } from '../runtime/shapes'

const emit = defineEmits<{ add: [symbol: string] }>()
const { t } = useI18n()
const groups = (['electrical', 'process', 'display', 'control'] as const).map((id) => ({ id, items: symbols.filter((s) => s.group === id) }))

const Picture = (props: { symbol: SymbolDef }) => {
  const s = props.symbol
  const values = Object.fromEntries(s.props.map((p) => [p.id, ['label', 'title', 'unit'].includes(p.id) ? '' : p.id === 'text' ? 'Aa' : p.default]))
  return renderShapes(drawNode(s, values, s.width, s.height).shapes)
}
Picture.props = ['symbol']

function drag(e: DragEvent, id: string): void {
  e.dataTransfer?.setData('application/x-aiiot-symbol', id)
}
</script>

<template>
  <div class="palette">
    <section v-for="g in groups" :key="g.id">
      <h3 class="tiny muted">{{ t(`scada.symbolGroup.${g.id}`) }}</h3>
      <div class="items">
        <button v-for="s in g.items" :key="s.id" type="button" draggable="true" :data-symbol="s.id" @dragstart="drag($event, s.id)" @click="emit('add', s.id)">
          <svg class="scada" :viewBox="`-6 -6 ${s.width + 12} ${s.height + 12}`" aria-hidden="true"><Picture :symbol="s" /></svg>
          <span class="tiny ellipsis">{{ t(`scada.symbol.${s.id}`) }}</span>
        </button>
      </div>
    </section>
  </div>
</template>

<style scoped>
h3 {
  margin: var(--s-s) 0 var(--s-xxs);
}
.items {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--s-xs);
}
button {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  padding: 6px 4px;
  border: 1px solid var(--c-hairline);
  border-radius: 10px;
  background: var(--c-surface);
  color: var(--c-regular);
  cursor: grab;
}
button:hover {
  border-color: var(--c-primary);
}
svg {
  width: 100%;
  height: 40px;
}
span {
  max-width: 100%;
}
</style>
