<script setup lang="ts">
import en from 'element-plus/es/locale/lang/en'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api } from '@/api'

const { locale, t } = useI18n()
const current = useRoute()
/** Screens fill the window, so the note about their data goes above all of it. */
const sample = computed(() => api.features.sampleScreens && /^\/(screens|shared)\/|^\/w\/[^/]+\/screens$/.test(current.path))
const elementLocale = computed(() => (locale.value === 'zh-CN' ? zhCn : en))
</script>

<template>
  <el-config-provider :locale="elementLocale">
    <div v-if="sample" class="sample-note" role="note">{{ t('sample.screens') }}</div>
    <!-- Full-window pages have no shell to reread them after a language change. -->
    <router-view v-slot="{ Component, route }">
      <component :is="Component" :key="route.meta.full ? `${locale}:${route.path}` : undefined" />
    </router-view>
  </el-config-provider>
</template>

<style scoped>
.sample-note {
  position: fixed;
  bottom: var(--s-s);
  left: 50%;
  z-index: 3000;
  max-width: 92vw;
  padding: var(--s-xs) var(--s-m);
  border: 1px solid var(--c-warning);
  border-radius: var(--r-banner);
  background: var(--c-surface);
  color: var(--c-ink);
  font-size: 13px;
  transform: translateX(-50%);
  pointer-events: none;
}
</style>
