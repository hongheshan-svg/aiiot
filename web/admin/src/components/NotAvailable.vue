<script setup lang="ts">
// What the server does not offer yet: said plainly, with nothing in its place.
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
</script>

<template>
  <section class="card">
    <el-empty :description="t('unavailable.title')">
      <p class="muted small">{{ t('unavailable.text') }}</p>
    </el-empty>
  </section>
</template>
