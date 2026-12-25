<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { newId } from '../model/document'
import type { Layer, ScreenDocument } from '../model/types'

const props = defineProps<{ document: ScreenDocument }>()
const emit = defineEmits<{ change: [next: ScreenDocument] }>()
const { t } = useI18n()

const set = (layers: Layer[]) => emit('change', { ...props.document, layers })
const patch = (id: string, change: Partial<Layer>) => set(props.document.layers.map((l) => (l.id === id ? { ...l, ...change } : l)))
const add = () => set([...props.document.layers, { id: newId('layer'), name: String(props.document.layers.length + 1), visible: true, locked: false }])
function move(index: number, by: number): void {
  const layers = [...props.document.layers]
  const [item] = layers.splice(index, 1)
  layers.splice(index + by, 0, item!)
  set(layers)
}
/** What was on it moves to the first remaining layer. */
function drop(id: string): void {
  const layers = props.document.layers.filter((l) => l.id !== id)
  const home = layers[0]!.id
  const rehome = <T extends { layer: string }>(item: T) => (item.layer === id ? { ...item, layer: home } : item)
  emit('change', { ...props.document, layers, nodes: props.document.nodes.map(rehome), links: props.document.links.map(rehome) })
}
</script>

<template>
  <div class="stack">
    <!-- The top of the list is drawn on top. -->
    <section v-for="(layer, i) in [...document.layers].reverse()" :key="layer.id" class="layer">
      <el-input :model-value="layer.name" size="small" :aria-label="t('scada.editor.layerName')" @change="(v: string) => patch(layer.id, { name: v })" />
      <div class="row">
        <el-checkbox :model-value="layer.visible" @change="(v) => patch(layer.id, { visible: !!v })">{{ t('scada.editor.visible') }}</el-checkbox>
        <el-checkbox :model-value="layer.locked" @change="(v) => patch(layer.id, { locked: !!v })">{{ t('scada.editor.lock') }}</el-checkbox>
      </div>
      <div class="row">
        <el-button size="small" :disabled="i === 0" @click="move(document.layers.length - 1 - i, 1)">{{ t('scada.editor.raise') }}</el-button>
        <el-button size="small" :disabled="i === document.layers.length - 1" @click="move(document.layers.length - 1 - i, -1)">{{ t('scada.editor.lower') }}</el-button>
        <el-button size="small" link type="danger" :disabled="document.layers.length === 1" @click="drop(layer.id)">{{ t('scada.editor.removeLayer') }}</el-button>
      </div>
    </section>
    <el-button @click="add">{{ t('scada.editor.addLayer') }}</el-button>
  </div>
</template>

<style scoped>
.layer {
  display: flex;
  flex-direction: column;
  gap: var(--s-xxs);
  padding-bottom: var(--s-s);
  border-bottom: 1px solid var(--c-hairline);
}
.el-button + .el-button {
  margin-left: 0;
}
</style>
