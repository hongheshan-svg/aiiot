import { createRouter, createWebHistory } from 'vue-router'
import { visibleNavigation } from '@/lib/nav'
import { linePath } from '@/lib/paths'
import { useSession } from '@/stores/session'

const platformPages: Record<string, () => Promise<unknown>> = {
  overview: () => import('@/views/platform/Overview.vue'),
  onboarding: () => import('@/views/platform/Onboarding.vue'),
  catalog: () => import('@/views/platform/Catalog.vue'),
  categories: () => import('@/views/admin/Categories.vue'),
  search: () => import('@/views/platform/Search.vue'),
  'app-users': () => import('@/views/admin/AppUsers.vue'),
  conversations: () => import('@/views/admin/Conversations.vue'),
  agents: () => import('@/views/admin/Agents.vue'),
  brand: () => import('@/views/admin/Brands.vue'),
  services: () => import('@/views/admin/Services.vue'),
  usage: () => import('@/views/admin/Usage.vue'),
  admins: () => import('@/views/admin/Accounts.vue'),
  audit: () => import('@/views/admin/Audit.vue'),
  tenants: () => import('@/views/admin/Tenants.vue'),
}

export const router = createRouter({
  // The sub-path the console is served under comes from <base href>.
  history: createWebHistory(new URL(document.baseURI).pathname),
  scrollBehavior: (to, from) => (to.path === from.path ? false : { top: 0 }),
  routes: [
    { path: '/login', component: () => import('@/views/Login.vue') },
    // Screens fill the window; a shared one needs no account and leads nowhere.
    { path: '/screens/:line/:id/edit', component: () => import('@/scada/pages/EditorPage.vue'), meta: { full: true } },
    { path: '/screens/:line/:id/run', component: () => import('@/scada/pages/RunPage.vue'), meta: { full: true } },
    { path: '/shared/:token', component: () => import('@/scada/pages/SharedPage.vue'), meta: { full: true, public: true } },
    { path: '/scada-probe', component: () => import('@/scada/pages/ProbePage.vue'), meta: { full: true, public: true } },
    {
      path: '/',
      component: () => import('@/components/Shell.vue'),
      children: [
        // Filled in by the guard: it depends on the tenant's product lines.
        { path: '', component: () => import('@/views/NotFound.vue'), meta: { home: true } },
        ...Object.entries(platformPages).map(([id, component]) => ({ path: `platform/${id}`, component, meta: { nav: id } })),
        // Addresses hold ids only: never a phone number or an e-mail address.
        { path: 'platform/app-users/:id', component: () => import('@/views/admin/AppUserDetail.vue'), meta: { nav: 'app-users' } },
        { path: 'platform/conversations/:id', component: () => import('@/views/admin/ConversationDetail.vue'), meta: { nav: 'conversations' } },
        { path: 'find/:id', component: () => import('@/views/platform/Find.vue') },
        { path: 'w/:line', redirect: (to) => linePath(String(to.params.line)) },
        { path: 'w/:line/devices/:id', component: () => import('@/views/workspace/DeviceDetail.vue'), meta: { page: 'devices' } },
        { path: 'w/:line/products/:id', component: () => import('@/views/workspace/ProductDetail.vue'), meta: { page: 'products' } },
        { path: 'w/:line/firmware/:id', component: () => import('@/views/firmware/CampaignDetail.vue'), meta: { page: 'firmware' } },
        { path: 'w/:line/:page', component: () => import('@/views/workspace/LinePage.vue') },
        { path: ':rest(.*)*', component: () => import('@/views/NotFound.vue') },
      ],
    },
  ],
})

router.beforeEach((to) => {
  const session = useSession()
  if (to.meta.public) return true
  if (to.path === '/login') return session.user ? session.home : true
  if (!session.user || !session.context) return { path: '/login', query: { next: to.fullPath } }
  if (to.meta.home) return session.home
  // A line the tenant does not have, for example after switching tenants.
  if (to.params.line && !session.lines.some((l) => l.id === to.params.line)) return session.home
  if (to.path.startsWith('/platform/')) {
    const id = to.path.split('/')[2]
    if (!visibleNavigation(session.can).some((g) => g.items.some((i) => i.id === id))) return session.home
  }
  return true
})
