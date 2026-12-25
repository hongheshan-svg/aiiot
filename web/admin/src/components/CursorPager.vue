<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import '@/i18n/admin'

defineProps<{ number: number; hasNext: boolean }>()
defineEmits<{ previous: []; next: [] }>()
const { t } = useI18n()
</script>

<template>
  <div v-if="number > 1 || hasNext" class="row pager">
    <el-button :disabled="number === 1" @click="$emit('previous')">{{ t('common.previous') }}</el-button>
    <span class="num small">{{ t('adm.page', { n: number }) }}</span>
    <el-button :disabled="!hasNext" @click="$emit('next')">{{ t('common.next') }}</el-button>
  </div>
</template>

<style scoped>
.pager {
  justify-content: flex-end;
  margin-top: var(--s-m);
}
</style>
