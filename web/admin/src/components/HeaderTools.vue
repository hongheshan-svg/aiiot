<script setup lang="ts">
import { reactive } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, backend } from '@/api'
import { scenario, setScenario, type Scenario } from '@/api/fake/scenario'
import { locales, setLocale, type Locale } from '@/i18n'
import { useSession } from '@/stores/session'
import { themeChoice, type ThemeChoice } from '@/theme/useTheme'
import AppIcon from './AppIcon.vue'

defineProps<{ languageOnly?: boolean }>()

const { t, locale } = useI18n()
const session = useSession()
const demo = reactive<Scenario>({ ...scenario })
const themes: { id: ThemeChoice; icon: string }[] = [
  { id: 'system', icon: 'monitor' },
  { id: 'light', icon: 'sun' },
  { id: 'dark', icon: 'moon' },
]

async function language(tag: Locale) {
  setLocale(tag)
  // Kept with the account for the next sign-in; the page does not wait for it.
  if (session.user) void api.auth.setLocale(tag).catch(() => {})
  await session.refresh()
}

/** Reloads, so that every page reads again under the new scenario. */
function apply() {
  setScenario({ ...demo })
  // Without the query: a ?scenario= in the address would win over the choice.
  location.assign(location.pathname)
}
</script>

<template>
  <el-popover v-if="backend === 'fake' && !languageOnly" trigger="click" :width="300">
    <template #reference>
      <el-button text circle :aria-label="t('demo.title')" :title="t('demo.title')">
        <AppIcon name="flask" />
      </el-button>
    </template>
    <div class="stack">
      <strong>{{ t('demo.title') }}</strong>
      <p class="small muted">{{ t('demo.note') }}</p>
      <label class="row"><span>{{ t('demo.slow') }}</span><span class="spacer" /><el-switch v-model="demo.slow" /></label>
      <label class="row"><span>{{ t('demo.empty') }}</span><span class="spacer" /><el-switch v-model="demo.empty" /></label>
      <label>
        {{ t('demo.fail') }}
        <el-select v-model="demo.fail" :teleported="false">
          <el-option v-for="v in ['off', 'once', 'always']" :key="v" :value="v" :label="t(`demo.failMode.${v}`)" />
        </el-select>
      </label>
      <el-button type="primary" @click="apply">{{ t('demo.apply') }}</el-button>
    </div>
  </el-popover>

  <el-dropdown trigger="click" @command="language">
    <el-button text round :aria-label="t('header.language')">
      <AppIcon name="globe" />
      <span class="lang">{{ locales.find((l) => l.tag === locale)?.label }}</span>
    </el-button>
    <template #dropdown>
      <el-dropdown-menu>
        <el-dropdown-item v-for="l in locales" :key="l.tag" :command="l.tag" :disabled="l.tag === locale">{{ l.label }}</el-dropdown-item>
      </el-dropdown-menu>
    </template>
  </el-dropdown>

  <el-dropdown trigger="click" @command="(v: ThemeChoice) => (themeChoice = v)">
    <el-button text circle :aria-label="t('header.theme')" :title="t('header.theme')">
      <AppIcon :name="themes.find((x) => x.id === themeChoice)!.icon" />
    </el-button>
    <template #dropdown>
      <el-dropdown-menu>
        <el-dropdown-item v-for="x in themes" :key="x.id" :command="x.id" :disabled="x.id === themeChoice">
          {{ t(`theme.${x.id}`) }}
        </el-dropdown-item>
      </el-dropdown-menu>
    </template>
  </el-dropdown>
</template>

<style scoped>
.lang {
  margin-left: 6px;
  font-weight: 400;
}
p {
  margin: 0;
}
</style>
