<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import '@/i18n/admin'

const { t } = useI18n()
</script>

<template>
  <el-alert type="info" :title="t('adm.denied')" :closable="false" show-icon />
</template>
