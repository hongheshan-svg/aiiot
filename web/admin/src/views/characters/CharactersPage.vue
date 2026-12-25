<script setup lang="ts">
// Characters of a product line: with the server they are its templates.
import { api } from '@/api'
import Agents from '@/views/admin/Agents.vue'
import CharacterList from './CharacterList.vue'
import type { Line } from '@/workspaces/types'

defineOptions({ inheritAttrs: false })
defineProps<{ line: Line }>()
</script>

<template>
  <CharacterList v-if="api.features.agents" :line="line" />
  <Agents v-else />
</template>
