<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api } from '@/api'
import { act } from '@/lib/actions'
import { formatDateTime } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import type { ShareLink } from '../model/service'
import type { Screen, Site } from '../model/types'

const props = defineProps<{ screen: Screen; sites: Site[] }>()
const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()
const router = useRouter()

const version = ref(props.screen.versions.at(-1)!.number)
const site = ref(props.sites[0]?.id ?? '')
const hours = ref(24)
const origins = ref('')
const durations = [['h1', 1], ['h24', 24], ['d7', 168], ['d30', 720]] as const
const { data: links, reload } = useAsync(() => api.scada.shares(props.screen.id))
const list = computed(() => [...(links.value ?? [])].reverse())

async function create(): Promise<void> {
  const embedOrigins = origins.value.split('\n').map((o) => o.trim()).filter(Boolean)
  if (await act(() => api.scada.createShare({ screenId: props.screen.id, version: version.value, siteId: site.value, hours: hours.value, embedOrigins }))) await reload()
}
async function revoke(token: string): Promise<void> {
  if (await act(() => api.scada.revokeShare(token))) await reload()
}
const url = (link: ShareLink) => new URL(router.resolve(`/shared/${link.token}`).href, location.origin).href
const frame = (link: ShareLink) => `<iframe src="${url(link)}" width="1280" height="720" referrerpolicy="no-referrer"></iframe>`
const copy = (text: string) => act(() => navigator.clipboard.writeText(text), t('common.copied'))
const siteName = (id: string) => props.sites.find((s) => s.id === id)?.name ?? id
</script>

<template>
  <el-dialog :model-value="true" :title="t('scada.share.title', { name: screen.name })" width="min(620px, 94%)" @close="emit('close')">
    <div class="stack">
      <p class="muted small">{{ t('scada.share.note') }}</p>
      <el-form label-position="top" @submit.prevent>
        <div class="grid grid-3">
          <el-form-item :label="t('scada.share.version')">
            <el-select v-model="version">
              <el-option v-for="v in screen.versions" :key="v.number" :value="v.number" :label="t('scada.list.version', { n: v.number })" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('scada.share.site')">
            <el-select v-model="site" filterable>
              <el-option v-for="s in sites" :key="s.id" :value="s.id" :label="s.name" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('scada.share.expires')">
            <el-select v-model="hours">
              <el-option v-for="[key, value] in durations" :key="key" :value="value" :label="t(`scada.share.hours.${key}`)" />
            </el-select>
          </el-form-item>
        </div>
        <el-form-item :label="t('scada.share.origins')">
          <el-input v-model="origins" type="textarea" :rows="2" placeholder="https://portal.example.com" />
          <span class="muted tiny">{{ t('scada.share.originsNote') }}</span>
        </el-form-item>
        <el-button type="primary" :disabled="!site" @click="create">{{ t('scada.share.create') }}</el-button>
      </el-form>
      <h3>{{ t('scada.share.existing') }}</h3>
      <p v-if="!list.length" class="muted">{{ t('scada.share.none') }}</p>
      <section v-for="link in list" :key="link.token" class="link">
        <div class="row">
          <strong>{{ t('scada.list.version', { n: link.version }) }} · {{ siteName(link.siteId) }}</strong>
          <span class="muted small">{{ t('scada.share.until', { time: formatDateTime(link.expiresAt, locale) }) }}</span>
        </div>
        <div class="row">
          <el-input class="grow" :model-value="url(link)" readonly :aria-label="t('scada.share.link')" />
          <el-button @click="copy(url(link))">{{ t('scada.share.copy') }}</el-button>
          <a :href="url(link)" target="_blank" rel="noopener">{{ t('scada.share.open') }}</a>
          <el-button link type="danger" @click="revoke(link.token)">{{ t('scada.share.revoke') }}</el-button>
        </div>
        <div v-if="link.embedOrigins.length" class="row">
          <span class="muted small">{{ t('scada.share.embed') }} · {{ link.embedOrigins.join(' ') }}</span>
          <el-input class="grow" :model-value="frame(link)" readonly :aria-label="t('scada.share.embed')" />
          <el-button @click="copy(frame(link))">{{ t('scada.share.copy') }}</el-button>
        </div>
      </section>
      <p class="muted tiny">{{ t('scada.share.fake') }}</p>
    </div>
  </el-dialog>
</template>

<style scoped>
p,
h3 {
  margin: 0;
}
.grow {
  flex: 1;
  min-width: 200px;
}
.link {
  display: flex;
  flex-direction: column;
  gap: var(--s-xs);
  padding-bottom: var(--s-m);
  border-bottom: 1px solid var(--c-hairline);
}
</style>
