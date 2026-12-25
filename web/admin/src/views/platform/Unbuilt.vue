<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import Placeholder from '@/views/Placeholder.vue'

const { t } = useI18n()
const page = String(useRoute().params.page)
</script>

<template>
  <Placeholder :title="t(`nav.${page}`)" :text="t(`placeholder.${page}`)" />
</template>
