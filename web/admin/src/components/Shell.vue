<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { visibleNavigation } from '@/lib/nav'
import { useSession } from '@/stores/session'
import AppIcon from './AppIcon.vue'
import BrandMark from './BrandMark.vue'
import HeaderTools from './HeaderTools.vue'

const { t, locale } = useI18n()
const route = useRoute()
const router = useRouter()
const session = useSession()

const groups = computed(() =>
  session.context && session.user ? visibleNavigation(session.context, session.user) : [],
)

async function switchTenant(id: string) {
  await session.switchTenant(id)
  await router.push('/overview')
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
      <router-link to="/overview" class="brand">
        <BrandMark :size="36" :name="session.context.brand.name" :url="session.context.brand.logo_url" />
        <span class="brand-text">
          <strong class="ellipsis" :title="session.context.brand.name">{{ session.context.brand.name }}</strong>
          <span class="tiny muted ellipsis">{{ t('app.console') }}</span>
        </span>
      </router-link>
      <nav :aria-label="t('app.mainMenu')">
        <template v-for="group in groups" :key="group.id">
          <p v-if="group.id !== 'home'" class="group">{{ t(`nav.group.${group.id}`) }}</p>
          <router-link
            v-for="item in group.items"
            :key="item.id"
            :to="`/${item.id}`"
            class="item"
            :class="{ active: route.meta.nav === item.id }"
            :title="t(`nav.${item.id}`)"
          >
            <AppIcon :name="item.icon" />
            <span class="label ellipsis">{{ t(`nav.${item.id}`) }}</span>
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
