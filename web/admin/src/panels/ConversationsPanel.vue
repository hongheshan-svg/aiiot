<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import TalkGrant from '@/components/TalkGrant.vue'
import TalkList from '@/components/TalkList.vue'
import { useSession } from '@/stores/session'
import type { PanelProps } from './props'
import '@/i18n/admin'

defineProps<PanelProps>()
const { t } = useI18n()
const session = useSession()
</script>

<template>
  <TalkGrant v-if="!session.can('conversation.read')" />
  <div v-else class="stack">
    <el-alert type="warning" :title="t('adm.talk.recorded')" :description="t('adm.talk.only')" :closable="false" show-icon />
    <TalkList :key="device.id" :device-id="device.id" />
  </div>
</template>
