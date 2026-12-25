<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import PageHeader from '@/components/PageHeader.vue'
import TalkGrant from '@/components/TalkGrant.vue'
import TalkList from '@/components/TalkList.vue'
import { useSession } from '@/stores/session'
import type { Device } from '@/api/types'
import type { Line } from '@/workspaces/types'
import '@/i18n/admin'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ line?: Line }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()

const userId = computed(() => (typeof route.query.user === 'string' ? route.query.user : ''))
const deviceId = computed(() => (typeof route.query.device === 'string' ? route.query.device : ''))
const found = ref<Device[]>([])
const searching = ref(false)

async function search(text: string) {
  searching.value = true
  try {
    found.value = (await api.devices.list({ search: text, categories: props.line?.categories, limit: 20 })).items
  } catch {
    found.value = []
  } finally {
    searching.value = false
  }
}
if (session.can('conversation.read')) void search('')

// Only ids ever go into the address.
const choose = (id: string) => router.replace({ query: id ? { device: id } : {} })
</script>

<template>
  <PageHeader :title="t('nav.conversations')" :subtitle="t('adm.talk.subtitle')" />
  <TalkGrant v-if="!session.can('conversation.read')" />
  <div v-else class="stack">
    <el-alert type="warning" :title="t('adm.talk.recorded')" :description="t('adm.talk.only')" :closable="false" show-icon />
    <section class="card row">
      <template v-if="userId">
        <span class="wrap-any">{{ t('adm.talk.userChosen', { id: userId }) }}</span>
        <el-button @click="choose('')">{{ t('common.clearFilters') }}</el-button>
      </template>
      <template v-else>
        <el-select
          :model-value="deviceId" class="picker" filterable remote clearable :remote-method="search" :loading="searching"
          :placeholder="t('adm.talk.chooseDevice')" :aria-label="t('adm.talk.chooseDevice')" @update:model-value="(v: string) => choose(v ?? '')"
        >
          <el-option v-for="d in found" :key="d.id" :value="d.id" :label="[d.name, d.serial_number || d.device_key].filter((x, i, all) => x && all.indexOf(x) === i).join(' · ')" />
        </el-select>
        <span class="small muted">{{ t('adm.talk.userHint') }}</span>
      </template>
    </section>
    <TalkList v-if="userId || deviceId" :key="userId || deviceId" :user-id="userId || undefined" :device-id="deviceId || undefined" />
    <p v-else class="card muted">{{ t('adm.talk.choose') }}</p>
  </div>
</template>

<style scoped>
.picker {
  width: 360px;
  max-width: 100%;
}
</style>
