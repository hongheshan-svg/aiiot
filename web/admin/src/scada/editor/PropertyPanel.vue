<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { updateNode } from '../model/document'
import type { PropDef, PropValue, ReadBinding, ScadaProduct, ScreenDocument, ScreenNode } from '../model/types'
import { pictures, symbolOf } from '../symbols/library'
import BindingPicker from './BindingPicker.vue'

const props = defineProps<{ document: ScreenDocument; selected: string[]; products: ScadaProduct[] }>()
const emit = defineEmits<{ change: [next: ScreenDocument] }>()
const { t } = useI18n()

const nodes = computed(() => props.document.nodes.filter((n) => props.selected.includes(n.id)))
const node = computed(() => (nodes.value.length === 1 ? nodes.value[0]! : null))
const link = computed(() => (!nodes.value.length && props.selected.length === 1 ? props.document.links.find((l) => l.id === props.selected[0]) : undefined))
const symbol = computed(() => (node.value ? symbolOf(node.value.symbol)! : null))

const fields = ['x', 'y', 'width', 'height', 'rotation'] as const
const patch = (change: Partial<ScreenNode>) => emit('change', updateNode(props.document, node.value!.id, change))
const setProp = (id: string, value: PropValue) => patch({ props: { ...node.value!.props, [id]: value } })
const setLink = (change: { flow?: ReadBinding | null; vertices?: [] }) =>
  emit('change', { ...props.document, links: props.document.links.map((l) => (l.id === link.value!.id ? { ...l, ...change } : l)) })

const MAX_PICTURE = 300 * 1024
/** Only raster pictures, read into the document: nothing is fetched later. */
function upload(prop: PropDef, event: Event): void {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  if (!['image/png', 'image/jpeg', 'image/webp'].includes(file.type) || file.size > MAX_PICTURE) {
    ElMessage.error(t('scada.upload.invalid'))
    return
  }
  const reader = new FileReader()
  reader.onload = () => setProp(prop.id, String(reader.result))
  reader.readAsDataURL(file)
}
</script>

<template>
  <div class="stack">
    <template v-if="node && symbol">
      <h3>{{ t(`scada.symbol.${symbol.id}`) }}</h3>
      <label v-for="prop in symbol.props" :key="prop.id" class="field small">
        {{ t(`scada.prop.${prop.id}`) }}
        <el-input v-if="prop.type === 'text'" :model-value="String(node.props[prop.id] ?? '')" size="small" maxlength="60" :data-prop="prop.id" @change="(v: string) => setProp(prop.id, v)" />
        <el-input-number v-else-if="prop.type === 'number'" :model-value="Number(node.props[prop.id])" size="small" controls-position="right" @change="(v) => v !== undefined && setProp(prop.id, v)" />
        <el-switch v-else-if="prop.type === 'boolean'" :model-value="!!node.props[prop.id]" @change="(v) => setProp(prop.id, !!v)" />
        <el-select v-else-if="prop.type === 'select'" :model-value="String(node.props[prop.id])" size="small" @change="(v: string) => setProp(prop.id, v)">
          <el-option v-for="o in prop.options" :key="o" :value="o" :label="t(`scada.option.${o}`)" />
        </el-select>
        <template v-else>
          <el-select :model-value="String(node.props[prop.id]).startsWith('data:') ? 'uploaded' : String(node.props[prop.id])" size="small" @change="(v: string) => setProp(prop.id, v)">
            <el-option v-for="o in pictures" :key="o" :value="o" :label="t(`scada.option.${o}`)" />
            <el-option v-if="String(node.props[prop.id]).startsWith('data:')" value="uploaded" :label="t('scada.option.uploaded')" disabled />
          </el-select>
          <input type="file" accept="image/png,image/jpeg,image/webp" :aria-label="t('scada.option.upload')" @change="upload(prop, $event)" />
          <span class="muted tiny">{{ t('scada.upload.hint') }}</span>
        </template>
      </label>
      <h3>{{ t('scada.editor.position') }}</h3>
      <div class="pairs">
        <label v-for="f in fields" :key="f" class="field small">
          {{ t(`scada.editor.${f}`) }}
          <el-input-number :model-value="node[f]" size="small" :controls="false" :data-field="f" @change="(v) => v !== undefined && patch({ [f]: f === 'width' || f === 'height' ? Math.max(10, Math.round(v)) : Math.round(v) })" />
        </label>
        <label class="field small">
          {{ t('scada.editor.layer') }}
          <el-select :model-value="node.layer" size="small" @change="(v: string) => patch({ layer: v })">
            <el-option v-for="l in document.layers" :key="l.id" :value="l.id" :label="l.name" />
          </el-select>
        </label>
      </div>
    </template>
    <template v-else-if="link">
      <h3>{{ t(`scada.editor.link.${link.kind}`) }}</h3>
      <BindingPicker :label="t('scada.editor.linkFlow')" :roles="document.roles" :products="products" :binding="link.flow" :accept="() => true" @change="(b) => setLink({ flow: b })" />
      <p class="muted tiny">{{ t('scada.editor.linkFlowNote') }}</p>
      <el-button size="small" :disabled="!link.vertices.length" @click="setLink({ vertices: [] })">{{ t('scada.editor.resetRoute') }}</el-button>
    </template>
    <p v-else-if="selected.length > 1" class="muted">{{ t('scada.editor.many', { n: nodes.length }) }}</p>
    <p v-else class="muted">{{ t('scada.editor.nothing') }}</p>
  </div>
</template>

<style scoped>
p,
h3 {
  margin: 0;
}
.field {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}
.pairs {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: var(--s-xs);
}
.pairs .el-input-number,
.field .el-input-number {
  width: 100%;
}
input[type='file'] {
  max-width: 100%;
}
</style>
