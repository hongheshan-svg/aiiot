<script setup lang="ts">
import en from 'element-plus/es/locale/lang/en'
import zhCn from 'element-plus/es/locale/lang/zh-cn'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const { locale } = useI18n()
const elementLocale = computed(() => (locale.value === 'zh-CN' ? zhCn : en))
</script>

<template>
  <el-config-provider :locale="elementLocale">
    <!-- Full-window pages have no shell to reread them after a language change. -->
    <router-view v-slot="{ Component, route }">
      <component :is="Component" :key="route.meta.full ? `${locale}:${route.path}` : undefined" />
    </router-view>
  </el-config-provider>
</template>
