import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { navigation, visibleNavigation } from '@/lib/nav'
import { useSession } from '@/stores/session'

const placeholders: RouteRecordRaw[] = navigation
  .flatMap((g) => g.items)
  .filter((i) => !i.built)
  .map((i) => ({ path: i.id, component: () => import('@/views/Placeholder.vue'), meta: { nav: i.id } }))

export const router = createRouter({
  // The sub-path the console is served under comes from <base href>.
  history: createWebHistory(new URL(document.baseURI).pathname),
  scrollBehavior: (to, from) => (to.path === from.path ? false : { top: 0 }),
  routes: [
    { path: '/login', component: () => import('@/views/Login.vue') },
    {
      path: '/',
      component: () => import('@/components/Shell.vue'),
      children: [
        { path: '', redirect: '/overview' },
        { path: 'overview', component: () => import('@/views/Overview.vue'), meta: { nav: 'overview' } },
        { path: 'devices', component: () => import('@/views/devices/DeviceList.vue'), meta: { nav: 'devices' } },
        { path: 'devices/:id', component: () => import('@/views/devices/DeviceDetail.vue'), meta: { nav: 'devices' } },
        { path: 'products', component: () => import('@/views/products/ProductList.vue'), meta: { nav: 'products' } },
        { path: 'products/:id', component: () => import('@/views/products/ProductDetail.vue'), meta: { nav: 'products' } },
        { path: 'characters', component: () => import('@/views/characters/CharacterList.vue'), meta: { nav: 'characters' } },
        ...placeholders,
        { path: ':rest(.*)*', component: () => import('@/views/NotFound.vue') },
      ],
    },
  ],
})

router.beforeEach((to) => {
  const session = useSession()
  if (to.path === '/login') return session.user ? '/overview' : true
  if (!session.user || !session.context) return { path: '/login', query: { next: to.fullPath } }
  const nav = to.meta.nav as string | undefined
  if (nav) {
    const allowed = visibleNavigation(session.context, session.user).some((g) => g.items.some((i) => i.id === nav))
    if (!allowed) return '/overview'
  }
  return true
})
