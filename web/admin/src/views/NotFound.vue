<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import AsyncState from '@/components/AsyncState.vue'

const { t } = useI18n()
</script>

<template>
  <div class="card">
    <AsyncState :loading="false" :error="null" empty :empty-text="t('errors.resource.not_found')">
      <template #empty-action>
        <router-link to="/overview"><el-button>{{ t('placeholder.back') }}</el-button></router-link>
      </template>
    </AsyncState>
  </div>
</template>
