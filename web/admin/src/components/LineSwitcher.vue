<script setup lang="ts">
// Which product line the console is showing, or all of them.
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useCurrentLine, useLineWords } from '@/lib/lines'
import { linePath } from '@/lib/paths'
import { useSession } from '@/stores/session'
import AppIcon from './AppIcon.vue'
import LineBadge from './LineBadge.vue'

const { t } = useI18n()
const router = useRouter()
const session = useSession()
const words = useLineWords()
const current = useCurrentLine()

const open = (id: string) => router.push(id ? linePath(id) : '/platform/overview')
</script>

<template>
  <el-dropdown trigger="click" placement="bottom-start" class="switcher" @command="open">
    <button type="button" class="current" :aria-label="t('switcher.label')" :title="current ? words.name(current) : t('switcher.all')">
      <LineBadge :icon="current?.icon ?? 'globe'" :tone="current?.tone ?? 'blue'" :size="32" />
      <span class="text">
        <span class="tiny muted">{{ t(current ? 'switcher.line' : 'switcher.platform') }}</span>
        <strong class="ellipsis">{{ current ? words.name(current) : t('switcher.all') }}</strong>
      </span>
      <AppIcon name="next" :size="12" class="caret" />
    </button>
    <template #dropdown>
      <el-dropdown-menu class="line-menu">
        <el-dropdown-item command="" :class="{ chosen: !current }">
          <LineBadge icon="globe" tone="blue" :size="24" />
          <span class="option">{{ t('switcher.all') }}</span>
        </el-dropdown-item>
        <el-dropdown-item v-for="(l, i) in session.lines" :key="l.id" :command="l.id" :divided="i === 0" :class="{ chosen: current?.id === l.id }">
          <LineBadge :icon="l.icon" :tone="l.tone" :size="24" />
          <span class="option">{{ words.name(l) }}</span>
          <span v-if="l.generic" class="tiny muted tag">{{ t('ws.generic.badge') }}</span>
        </el-dropdown-item>
        <el-dropdown-item v-if="!session.lines.length" disabled>{{ t('switcher.none') }}</el-dropdown-item>
      </el-dropdown-menu>
    </template>
  </el-dropdown>
</template>

<style scoped>
.switcher {
  display: block;
  width: 100%;
}
.current {
  display: flex;
  align-items: center;
  gap: var(--s-s);
  width: 100%;
  padding: var(--s-xs);
  border: 1px solid var(--c-hairline);
  border-radius: 14px;
  background: var(--c-surface);
  color: var(--c-ink);
  text-align: left;
  cursor: pointer;
}
.text {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
}
.caret {
  transform: rotate(90deg);
  color: var(--c-secondary);
}
.option {
  margin-left: var(--s-s);
}
.tag {
  margin-left: var(--s-l);
}
.chosen {
  background: var(--c-primary-tint);
  font-weight: 600;
}
@media (max-width: 1180px) {
  .current {
    justify-content: center;
    padding: 5px;
  }
  .text,
  .caret {
    display: none;
  }
}
</style>
