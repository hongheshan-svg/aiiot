<script setup lang="ts">
// Release notes by language tag.
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'

const model = defineModel<Record<string, string>>({ required: true })
const { t } = useI18n()
const tag = ref('')
const bad = ref(false)

function add() {
  let canonical = ''
  try {
    canonical = new Intl.Locale(tag.value.trim()).toString()
  } catch {
    // Said below.
  }
  bad.value = !canonical || canonical in model.value
  if (bad.value) return
  model.value = { ...model.value, [canonical]: '' }
  tag.value = ''
}
</script>

<template>
  <div class="notes">
    <el-form-item v-for="(text, lang) in model" :key="lang" :label="t('fw.notesFor', { lang })">
      <el-input :model-value="text" type="textarea" :autosize="{ minRows: 2, maxRows: 6 }" :aria-label="t('fw.notesFor', { lang })" @update:model-value="(v: string) => (model = { ...model, [lang]: v })" />
    </el-form-item>
    <div class="row">
      <el-input v-model="tag" class="tag" :placeholder="t('fw.languageTag')" :aria-label="t('fw.languageTag')" @keydown.enter.prevent="add" />
      <el-button @click="add">{{ t('fw.addLanguage') }}</el-button>
    </div>
    <p v-if="bad" class="small bad" role="alert">{{ t('fw.badTag') }}</p>
  </div>
</template>

<style scoped>
.tag {
  width: 200px;
}
.bad {
  color: var(--c-danger);
}
</style>
