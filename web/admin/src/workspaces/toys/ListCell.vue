<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import BatteryMark from '@/components/BatteryMark.vue'
import CharacterAvatar from '@/components/CharacterAvatar.vue'
import DeviceName from '@/components/DeviceName.vue'
import StatusTag from '@/components/StatusTag.vue'
import { useFormat } from '@/lib/format'
import type { ListRow } from '../types'
import TalkState from './TalkState.vue'

const props = defineProps<{ column: string; row: ListRow }>()
const { t } = useI18n()
const fmt = useFormat()
const character = computed(() => props.row.summary?.character)
</script>

<template>
  <DeviceName v-if="column === 'toy'" :device="row.device!">
    <CharacterAvatar :name="character?.name ?? '?'" :hue="character?.hue ?? 220" />
  </DeviceName>
  <span v-else-if="column === 'owner'" class="num" :class="{ muted: !row.device!.owner_label && !row.device!.bound }">{{ row.device!.owner_label || t(row.device!.bound ? 'ws.toys.list.bound' : 'ws.toys.list.unbound') }}</span>
  <span v-else-if="column === 'character'">{{ character?.name ?? '—' }}</span>
  <BatteryMark v-else-if="column === 'battery'" :value="row.summary?.values.battery?.value" />
  <span v-else-if="column === 'talked'">{{ fmt.relative(row.summary?.last_conversation_at ?? null) }}</span>
  <span v-else-if="column === 'firmware'" class="num">{{ row.device!.firmware_version || '—' }}</span>
  <template v-else-if="column === 'state'">
    <StatusTag v-if="row.device!.status !== 'active'" :status="row.device!.status" />
    <TalkState v-else :talking="row.summary?.talking" :online="row.device!.online" />
  </template>
</template>
