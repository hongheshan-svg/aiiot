<script setup lang="ts">
// What a share link opens: one version of one screen at one site. No shell, no
// links out, no controls.
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { api } from '@/api'
import { errorText } from '@/lib/errors'
import { formatDateTime } from '@/lib/format'
import { useAsync } from '@/lib/useAsync'
import PanZoom from '../runtime/PanZoom.vue'
import ScreenView from '../runtime/ScreenView.vue'
import { useLive } from '../runtime/useLive'

const { t, locale } = useI18n()
const route = useRoute()
const token = String(route.params.token)
const { data, error } = useAsync(() => api.scada.openShare(token))
const { frame, interrupted } = useLive(() => data.value?.site.id, [() => data.value?.site.id], () => token)
const readable = computed(() => (data.value?.document.kind === 'wall' ? 0 : 0.62))
</script>

<template>
  <div class="shared">
    <p v-if="error" class="problem" role="alert">{{ errorText(error) }}</p>
    <template v-else-if="data">
      <header class="bar">
        <h1 class="ellipsis">{{ data.name }}</h1>
        <span class="muted ellipsis">{{ data.site.name }}</span>
        <span class="spacer" />
        <el-tag disable-transitions>{{ t('scada.shared.readOnly') }}</el-tag>
        <span class="muted small">{{ t('scada.shared.version', { n: data.version }) }} · {{ t('scada.shared.until', { time: formatDateTime(data.expiresAt, locale) }) }}</span>
      </header>
      <el-alert v-if="interrupted" type="error" :closable="false" show-icon :title="t('scada.run.interrupted')" />
      <main>
        <PanZoom :width="data.document.width" :height="data.document.height" :readable="readable">
          <ScreenView :document="data.document" :frame="frame" :devices="data.assignments" :products="data.products" />
        </PanZoom>
      </main>
    </template>
  </div>
</template>

<style scoped>
.shared {
  display: flex;
  flex-direction: column;
  height: 100vh;
  height: 100dvh;
}
.bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s-s);
  padding: var(--s-xs) var(--s-l);
  background: var(--c-surface);
  border-bottom: 1px solid var(--c-hairline);
}
h1 {
  font-size: 16px;
}
main {
  flex: 1;
  min-height: 0;
}
.problem {
  margin: auto;
  padding: var(--s-xl);
  color: var(--c-ink);
}
</style>
