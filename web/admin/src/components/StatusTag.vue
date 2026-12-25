<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { DeviceStatus } from '@/api/types'

defineProps<{ status: DeviceStatus }>()
const { t } = useI18n()
const type = { active: 'success', inactive: 'info', disabled: 'danger' } as const
</script>

<template>
  <el-tag :type="type[status]" effect="light" disable-transitions>{{ t(`device.status.${status}`) }}</el-tag>
</template>
