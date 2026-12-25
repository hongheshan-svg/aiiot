<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { errorText } from '@/lib/errors'
import AppIcon from './AppIcon.vue'

// The three states every page has besides its content.
defineProps<{ loading: boolean; error: unknown; empty?: boolean; emptyText?: string; rows?: number }>()
defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>

<template>
  <div v-if="loading" class="state-loading" role="status" :aria-label="t('common.loading')">
    <el-skeleton :rows="rows ?? 4" animated />
  </div>
  <div v-else-if="error" class="state" role="alert">
    <span class="bubble danger"><AppIcon name="alert" :size="24" /></span>
    <p>{{ errorText(error) }}</p>
    <el-button type="primary" @click="$emit('retry')">{{ t('common.retry') }}</el-button>
  </div>
  <div v-else-if="empty" class="state">
    <span class="bubble"><AppIcon name="file" :size="24" /></span>
    <p>{{ emptyText ?? t('common.empty') }}</p>
    <slot name="empty-action" />
  </div>
  <slot v-else />
</template>

<style scoped>
.state-loading {
  padding: var(--s-l);
}
.state {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--s-s);
  padding: 48px var(--s-l);
  text-align: center;
  color: var(--c-secondary);
}
.state p {
  margin: 0;
  max-width: 420px;
}
.bubble {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 56px;
  height: 56px;
  border-radius: 50%;
  color: #fff;
  background: var(--tone-gray);
}
.bubble.danger {
  background: var(--tone-red);
}
</style>
