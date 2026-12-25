<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useCurrentLine } from '@/lib/lines'
import { visibleNavigation } from '@/lib/nav'
import { linePath } from '@/lib/paths'
import { menuFor } from '@/workspaces/registry'
import { useSession } from '@/stores/session'
import AppIcon from './AppIcon.vue'
import BrandMark from './BrandMark.vue'
import HeaderTools from './HeaderTools.vue'
import LineSwitcher from './LineSwitcher.vue'

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()

const line = useCurrentLine()

interface Entry {
  id: string
  icon: string
  to: string
  label: string
  active: boolean
}

// Inside a line the menu is the line's; outside, the platform's.
const groups = computed<{ id: string; title: string; items: Entry[] }[]>(() => {
  const current = line.value
  if (current) {
    const page = String(route.meta.page ?? route.params.page)
    const items = menuFor(current).filter((e) => !e.permission || session.can(e.permission)).map((e) => ({
      id: e.id, icon: e.icon, to: linePath(current.id, e.id), label: t(`ws.${current.module.id}.menu.${e.id}`), active: e.id === page,
    }))
    return [{ id: current.id, title: '', items }]
  }
  if (!session.user) return []
  const here = String(route.meta.nav ?? route.params.page)
  return visibleNavigation(session.can).map((g) => ({
    id: g.id,
    title: g.id === 'home' ? '' : t(`nav.group.${g.id}`),
    items: g.items.map((i) => ({ id: i.id, icon: i.icon, to: `/platform/${i.id}`, label: t(`nav.${i.id}`), active: i.id === here })),
  }))
})

async function switchTenant(id: string) {
  await session.switchTenant(id)
  await router.push(session.home)
}

function account(command: string) {
  if (command !== 'logout') return
  session.logout()
  void router.push('/login')
}
</script>

<template>
  <div v-if="session.context && session.user" class="shell">
    <aside class="side">
      <router-link :to="session.home" class="brand">
        <BrandMark :size="36" :name="session.context.brand.name" :url="session.context.brand.logo_url" />
        <span class="brand-text">
          <strong class="ellipsis" :title="session.context.brand.name">{{ session.context.brand.name }}</strong>
          <span class="tiny muted ellipsis">{{ t('app.console') }}</span>
        </span>
      </router-link>
      <LineSwitcher />
      <nav :aria-label="t('app.mainMenu')">
        <template v-for="group in groups" :key="group.id">
          <p v-if="group.title" class="group">{{ group.title }}</p>
          <router-link
            v-for="item in group.items"
            :key="item.id"
            :to="item.to"
            class="item"
            :class="{ active: item.active }"
            :title="item.label"
          >
            <AppIcon :name="item.icon" />
            <span class="label ellipsis">{{ item.label }}</span>
          </router-link>
        </template>
      </nav>
      <p class="platform tiny muted">{{ t('app.poweredBy') }}</p>
    </aside>

    <div class="main">
      <header class="top">
        <el-select
          v-if="session.isPlatform"
          class="tenant"
          :model-value="session.tenantId"
          :aria-label="t('header.tenant')"
          @change="switchTenant"
        >
          <template #prefix><AppIcon name="globe" :size="16" /></template>
          <el-option v-for="tenant in session.tenants" :key="tenant.id" :value="tenant.id" :label="tenant.name" />
        </el-select>
        <span v-else class="muted ellipsis">{{ session.context.tenant.name }}</span>
        <span class="spacer" />
        <HeaderTools />
        <el-dropdown trigger="click" @command="account">
          <button class="account" type="button">
            <span class="avatar">{{ session.user.username.slice(0, 1).toUpperCase() }}</span>
            <span class="who">{{ session.user.username }}</span>
          </button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item disabled>{{ session.user.email }}</el-dropdown-item>
              <el-dropdown-item disabled>{{ t(`role.${session.user.role}`) }}</el-dropdown-item>
              <el-dropdown-item divided command="logout">{{ t('header.signOut') }}</el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
      </header>
      <main class="content">
        <!-- Another tenant or language: everything is read again. -->
        <router-view :key="`${session.context.tenant.id}:${locale}:${route.path}`" />
      </main>
    </div>
  </div>
</template>

<style scoped>
.shell {
  --side: 224px;
  display: flex;
  min-height: 100vh;
}
.side {
  position: sticky;
  top: 0;
  display: flex;
  flex: none;
  flex-direction: column;
  width: var(--side);
  height: 100vh;
  padding: var(--s-l) var(--s-m);
  overflow-y: auto;
  background: var(--c-side);
  border-right: 1px solid var(--c-hairline);
}
.brand {
  display: flex;
  align-items: center;
  gap: var(--s-s);
  padding: 0 var(--s-xs) var(--s-m);
  color: var(--c-ink);
  text-decoration: none;
}
.brand-text {
  display: flex;
  flex-direction: column;
  min-width: 0;
}
.brand strong {
  font-size: 16px;
}
nav {
  margin-top: var(--s-m);
  width: 100%;
}
.group {
  margin: var(--s-ml) var(--s-m) var(--s-xxs);
  font-size: 12px;
  color: var(--c-secondary);
}
.item {
  display: flex;
  align-items: center;
  gap: var(--s-s);
  height: 36px;
  padding: 0 var(--s-m);
  border-radius: 18px;
  color: var(--c-regular);
  text-decoration: none;
}
.item:hover {
  background: var(--c-round-off);
  text-decoration: none;
}
.item.active {
  color: var(--c-primary-text);
  background: var(--c-primary-tint);
  font-weight: 600;
}
.platform {
  margin: auto var(--s-m) 0;
  padding-top: var(--s-l);
}
.main {
  display: flex;
  flex: 1;
  flex-direction: column;
  min-width: 0;
  /* The app's soft glow behind a page. */
  background:
    radial-gradient(520px 300px at 8% -60px, var(--halo-left), transparent 70%),
    radial-gradient(640px 340px at 85% -40px, var(--halo-right), transparent 70%);
  background-repeat: no-repeat;
}
.top {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  height: 60px;
  padding: 0 var(--s-xxl);
}
.tenant {
  width: 250px;
}
.account {
  display: flex;
  align-items: center;
  gap: var(--s-xs);
  padding: 2px var(--s-xs) 2px 2px;
  border: 0;
  border-radius: 20px;
  background: transparent;
  color: var(--c-ink);
  cursor: pointer;
}
.avatar {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  border-radius: 50%;
  color: var(--c-on-primary);
  background: var(--logo-gradient);
  font-weight: 600;
}
.content {
  flex: 1;
  width: 100%;
  max-width: 1680px;
  margin: 0 auto;
  padding: var(--s-xs) var(--s-xxl) var(--s-xxl);
}
@media (max-width: 1180px) {
  .shell {
    --side: 68px;
  }
  .side {
    align-items: center;
    padding-inline: var(--s-s);
  }
  .brand {
    padding-inline: 0;
  }
  .brand-text,
  .label,
  .platform {
    display: none;
  }
  .group {
    width: 24px;
    height: 1px;
    margin: var(--s-xs) auto;
    overflow: hidden;
    background: var(--c-hairline);
    color: transparent;
  }
  .item {
    justify-content: center;
    width: 44px;
    margin: 0 auto;
    padding: 0;
  }
  .top,
  .content {
    padding-inline: var(--s-l);
  }
  .who {
    display: none;
  }
}
</style>
