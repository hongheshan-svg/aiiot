<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import AppIcon from '@/components/AppIcon.vue'
import PageHeader from '@/components/PageHeader.vue'

const { t } = useI18n()
const route = useRoute()
</script>

<template>
  <PageHeader :title="t(`nav.${String(route.meta.nav)}`)" />
  <div class="card box">
    <span class="bubble"><AppIcon name="bulb" :size="28" /></span>
    <h2>{{ t('placeholder.title') }}</h2>
    <p class="muted">{{ t(`placeholder.${String(route.meta.nav)}`) }}</p>
    <router-link to="/overview"><el-button>{{ t('placeholder.back') }}</el-button></router-link>
  </div>
</template>

<style scoped>
.box {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: var(--s-s);
  padding: 72px var(--s-xl);
  text-align: center;
}
p {
  max-width: 460px;
  margin: 0 0 var(--s-s);
}
.bubble {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 64px;
  height: 64px;
  border-radius: 50%;
  color: #fff;
  background: var(--tone-yellow);
}
</style>
