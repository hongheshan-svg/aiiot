<script setup lang="ts">
// An icon is a name the app knows; one it does not have falls back. Any name can
// be typed: the suggestions are the ones the app's own code maps.
import { useI18n } from 'vue-i18n'
import { APP_ICONS } from '@/lib/appIcons'
import AppIcon from './AppIcon.vue'
import '@/i18n/admin'

defineProps<{ label: string; disabled?: boolean }>()
const model = defineModel<string>({ required: true })
const { t } = useI18n()
</script>

<template>
  <el-select v-model="model" filterable allow-create clearable default-first-option :disabled="disabled" :empty-values="['', null, undefined]" :value-on-clear="''" :placeholder="t('adm.disp.byDefault')" :aria-label="label">
    <el-option v-for="(file, name) in APP_ICONS" :key="name" :value="name" :label="name">
      <span class="option"><AppIcon :name="file" :size="16" />{{ name }}</span>
    </el-option>
  </el-select>
</template>

<style scoped>
.option {
  display: flex;
  align-items: center;
  gap: var(--s-s);
}
</style>
