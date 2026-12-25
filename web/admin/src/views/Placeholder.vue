<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AppIcon from '@/components/AppIcon.vue'
import PageHeader from '@/components/PageHeader.vue'
import { useSession } from '@/stores/session'

defineOptions({ inheritAttrs: false })
defineProps<{ title: string; text: string }>()
const { t } = useI18n()
const session = useSession()
</script>

<template>
  <PageHeader :title="title" />
  <div class="card box">
    <span class="bubble"><AppIcon name="bulb" :size="28" /></span>
    <h2>{{ t('placeholder.title') }}</h2>
    <p class="muted">{{ text }}</p>
    <router-link :to="session.home"><el-button>{{ t('placeholder.back') }}</el-button></router-link>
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
