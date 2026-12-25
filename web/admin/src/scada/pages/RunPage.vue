<script setup lang="ts">
import { computed, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api } from '@/api'
import AppIcon from '@/components/AppIcon.vue'
import AsyncState from '@/components/AsyncState.vue'
import HeaderTools from '@/components/HeaderTools.vue'
import { linePath } from '@/lib/paths'
import { useAsync } from '@/lib/useAsync'
import { useSession } from '@/stores/session'
import { resolveRoles } from '../model/binding'
import type { DemoConditions } from '../model/service'
import type { ScreenNode } from '../model/types'
import CommandProgress from '../runtime/CommandProgress.vue'
import ControlDialog from '../runtime/ControlDialog.vue'
import PanZoom from '../runtime/PanZoom.vue'
import ScreenView from '../runtime/ScreenView.vue'
import { useValueText, commandTime } from '../runtime/text'
import { useLive } from '../runtime/useLive'

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()
const show = useValueText()

const id = String(route.params.id)
const line = session.lines.find((l) => l.id === route.params.line)!
const conditions = shallowRef<DemoConditions>()
const { data, loading, error, reload } = useAsync(async () => {
  const [screen, context, now] = await Promise.all([api.scada.get(id), api.scada.context(line.categories), api.scada.conditions()])
  conditions.value = now
  return { screen, context }
})

/** `draft`, or a version number; the latest published one unless asked. */
const version = computed(() => {
  const screen = data.value?.screen
  if (!screen) return undefined
  if (route.query.version === 'draft') return 'draft' as const
  const wanted = Number(route.query.version) || screen.versions.at(-1)?.number
  return screen.versions.some((v) => v.number === wanted) ? wanted! : ('draft' as const)
})
const document = computed(() => {
  const screen = data.value?.screen
  if (!screen) return undefined
  return screen.versions.find((v) => v.number === version.value)?.document ?? screen.draft
})

/** Sites of this screen's line, with how many of its roles each cannot fill. */
const sites = computed(() => {
  const d = document.value
  if (!d) return []
  return data.value!.context.sites.map((site) => ({
    site,
    ...resolveRoles(d.roles, site, data.value!.screen.assignments[site.id]),
  }))
})
const chosen = computed(() => {
  const asked = sites.value.find((s) => s.site.id === route.query.site)
  return asked ?? [...sites.value].sort((a, b) => a.missing.length - b.missing.length)[0]
})
const missing = computed(() => chosen.value?.missing.map((r) => document.value!.roles.find((x) => x.id === r)!.label) ?? [])

const { frame, commands, interrupted } = useLive(() => chosen.value?.site.id, [() => chosen.value?.site.id])

const view = ref<InstanceType<typeof PanZoom>>()
const active = shallowRef<ScreenNode | null>(null)
const log = ref(false)
const query = (patch: Record<string, string>) => router.replace({ query: { ...route.query, ...patch } })

async function setCondition(patch: Partial<DemoConditions>): Promise<void> {
  conditions.value = await api.scada.setConditions(patch)
}

const root = ref<HTMLElement>()
function fullscreen(): void {
  if (window.document.fullscreenElement) void window.document.exitFullscreen()
  else void root.value?.requestFullscreen?.()
}
const wall = computed(() => document.value?.kind === 'wall')
</script>

<template>
  <div ref="root" class="run" :class="{ wall }">
    <header class="bar">
      <el-button text circle :aria-label="t('scada.run.back')" :title="t('scada.run.back')" @click="router.push(linePath(line.id, 'screens'))">
        <AppIcon name="back" />
      </el-button>
      <h1 class="name ellipsis">{{ data?.screen.name }}</h1>
      <el-select v-if="data" class="version" :model-value="version" :aria-label="t('scada.list.versions')" @change="(v: number | string) => query({ version: String(v) })">
        <el-option v-for="v in data.screen.versions" :key="v.number" :value="v.number" :label="t('scada.list.version', { n: v.number })" />
        <el-option value="draft" :label="t('scada.run.draft')" />
      </el-select>
      <el-select v-if="chosen" class="site" :model-value="chosen.site.id" :aria-label="t('scada.run.site')" filterable @change="(v: string) => query({ site: v })">
        <el-option v-for="s in sites" :key="s.site.id" :value="s.site.id" :label="s.missing.length ? t('scada.run.sites', { name: s.site.name, n: s.missing.length }) : s.site.name" />
      </el-select>
      <span class="spacer" />
      <div class="tools">
        <el-button text circle :aria-label="t('scada.run.zoomOut')" :title="t('scada.run.zoomOut')" @click="view?.zoomBy(0.8)">−</el-button>
        <el-button text circle :aria-label="t('scada.run.zoomIn')" :title="t('scada.run.zoomIn')" @click="view?.zoomBy(1.25)">+</el-button>
        <el-button text round @click="view?.fit(true)">{{ t('scada.run.fit') }}</el-button>
        <el-button text round class="wide" @click="fullscreen">{{ t('scada.run.fullscreen') }}</el-button>
        <el-popover v-if="conditions" trigger="click" :width="320">
          <template #reference>
            <el-button round>{{ t('scada.run.demo') }}</el-button>
          </template>
          <div class="stack demo">
            <p class="muted small">{{ t('scada.demo.note') }}</p>
            <label>
              {{ t('scada.demo.permission') }}
              <el-radio-group :model-value="conditions.permission" size="small" @change="(v) => setCondition({ permission: v as 'view' })">
                <el-radio-button v-for="p in ['view', 'edit', 'operate']" :key="p" :value="p">{{ t(`scada.permission.${p}`) }}</el-radio-button>
              </el-radio-group>
            </label>
            <label>
              {{ t('scada.demo.next') }}
              <el-select :model-value="conditions.nextResult" :teleported="false" @change="(v: DemoConditions['nextResult']) => setCondition({ nextResult: v })">
                <el-option v-for="v in ['ok', 'timeout', 'mismatch', 'rejected']" :key="v" :value="v" :label="t(`scada.demo.${v}`)" />
              </el-select>
            </label>
            <label v-for="key in ['encrypted', 'optIn', 'offline', 'stalled'] as const" :key="key" class="row">
              <span class="grow">{{ t(`scada.demo.${key}`) }}</span>
              <el-switch :model-value="conditions[key]" :data-demo="key" @change="(v) => setCondition({ [key]: v })" />
            </label>
          </div>
        </el-popover>
        <el-button round @click="log = true">{{ t('scada.run.log') }}</el-button>
        <span class="wide tools"><HeaderTools /></span>
      </div>
    </header>

    <el-alert v-if="interrupted" type="error" :closable="false" show-icon :title="t('scada.run.interrupted')" />
    <el-alert v-if="conditions && !conditions.encrypted && conditions.optIn" type="warning" :closable="false" show-icon :title="t('scada.demo.optIn')" />
    <el-alert v-if="missing.length" type="info" :closable="false" :title="t('scada.run.missing', { roles: missing.join(t('common.listSeparator')) })" />

    <main :class="{ faded: interrupted }">
      <AsyncState :loading="loading && !data" :error="error" :empty="false" @retry="reload">
        <PanZoom v-if="document" ref="view" :width="document.width" :height="document.height" :readable="wall ? 0 : 0.62">
          <ScreenView
            :document="document"
            :frame="frame"
            :devices="chosen?.devices ?? {}"
            :products="data?.context.products ?? []"
            controllable
            @activate="active = $event"
          />
        </PanZoom>
      </AsyncState>
    </main>

    <ControlDialog
      v-if="active && chosen && frame && conditions && data"
      :node="active"
      :site="chosen.site"
      :devices="chosen.devices"
      :products="data.context.products"
      :frame="frame"
      :conditions="conditions"
      :commands="commands"
      @close="active = null"
    />

    <el-drawer v-model="log" :title="t('scada.run.log')" size="min(420px, 94%)">
      <p v-if="!commands.length" class="muted">{{ t('scada.run.noLog') }}</p>
      <div class="stack">
        <section v-for="c in commands" :key="c.id" class="entry">
          <strong>{{ c.siteName }} · {{ c.deviceName }}</strong>
          <p>{{ c.propertyName }}: {{ show(c.previous, c.unit) }} → {{ show(c.value, c.unit) }}</p>
          <p class="muted small">{{ c.actor }} · {{ session.user?.username }} · {{ commandTime(c, locale) }}</p>
          <CommandProgress :command="c" />
          <el-button v-if="c.phase === 'queued'" size="small" @click="api.scada.cancel(c.id)">{{ t('scada.run.cancelQueued') }}</el-button>
        </section>
      </div>
    </el-drawer>
  </div>
</template>

<style scoped>
.run.wall:fullscreen .bar {
  display: none;
}
.run {
  display: flex;
  flex-direction: column;
  height: 100vh;
  height: 100dvh;
  background: var(--c-page);
}
.bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s-xs);
  padding: var(--s-xs) var(--s-m);
  background: var(--c-surface);
  border-bottom: 1px solid var(--c-hairline);
}
.name {
  font-size: 16px;
  max-width: 340px;
}
.version {
  width: 110px;
}
.site {
  width: 250px;
}
.tools {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--s-xxs);
}
.tools .el-button + .el-button {
  margin-left: 0;
}
main {
  flex: 1;
  min-height: 0;
}
main.faded {
  opacity: 0.45;
  filter: grayscale(1);
}
.demo label {
  display: flex;
  flex-direction: column;
  gap: var(--s-xxs);
}
.demo label.row {
  flex-direction: row;
}
.grow {
  flex: 1;
}
.demo p,
.entry p {
  margin: 0;
}
.entry {
  padding-bottom: var(--s-m);
  border-bottom: 1px solid var(--c-hairline);
}
.el-alert {
  border-radius: 0;
}
@media (max-width: 700px) {
  .bar {
    gap: var(--s-xxs);
    padding: var(--s-xxs) var(--s-xs);
  }
  .name {
    flex: 1;
    min-width: 0;
  }
  .version {
    width: 92px;
  }
  .site {
    width: 100%;
    order: 5;
  }
  .spacer,
  .wide {
    display: none;
  }
}
</style>
