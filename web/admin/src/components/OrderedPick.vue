<script setup lang="ts">
// Some of the options, in an order of one's own.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import '@/i18n/admin'

const props = defineProps<{ options: { value: string; label: string }[]; label: string; limit?: number; disabled?: boolean }>()
const model = defineModel<string[]>({ required: true })
const { t } = useI18n()

const labelOf = (id: string) => props.options.find((o) => o.value === id)?.label ?? id
const rest = computed(() => props.options.filter((o) => !model.value.includes(o.value)))
const full = computed(() => model.value.length >= (props.limit ?? Infinity))

function move(at: number, by: number) {
  const next = [...model.value]
  next.splice(at + by, 0, ...next.splice(at, 1))
  model.value = next
}
</script>

<template>
  <div class="pick" role="group" :aria-label="label">
    <ol v-if="model.length">
      <li v-for="(id, i) in model" :key="id">
        <span class="ellipsis">{{ labelOf(id) }}</span>
        <template v-if="!disabled">
          <el-button link :disabled="i === 0" :aria-label="t('adm.disp.up', { name: labelOf(id) })" @click="move(i, -1)">↑</el-button>
          <el-button link :disabled="i === model.length - 1" :aria-label="t('adm.disp.down', { name: labelOf(id) })" @click="move(i, 1)">↓</el-button>
          <el-button link type="danger" :aria-label="t('adm.disp.removeItem', { name: labelOf(id) })" @click="model = model.filter((x) => x !== id)">×</el-button>
        </template>
      </li>
    </ol>
    <el-select
      v-if="!disabled && rest.length && !full"
      :model-value="''"
      :empty-values="[null, undefined, '']"
      :placeholder="label"
      :aria-label="label"
      size="small"
      class="add"
      @change="(id: string) => (model = [...model, id])"
    >
      <el-option v-for="o in rest" :key="o.value" :value="o.value" :label="o.label" />
    </el-select>
  </div>
</template>

<style scoped>
.pick {
  width: 100%;
  min-width: 0;
}
ol {
  margin: 0 0 var(--s-xs);
  padding: 0;
  list-style: none;
}
li {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  padding: 2px var(--s-s);
  border-bottom: 1px solid var(--c-hairline);
}
li > span {
  flex: 1;
}
li :deep(.el-button + .el-button) {
  margin: 0;
}
.add {
  width: 240px;
}
</style>
