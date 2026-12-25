import ElementPlus from 'element-plus'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import { createPinia } from 'pinia'
import { createApp } from 'vue'
import { setScenario } from '@/api/fake/scenario'
import { api, backend } from '@/api'
import App from './App.vue'
import { i18n } from './i18n'
import { router } from './router'
import { useSession } from './stores/session'
import './styles/base.css'
import './styles/element.css'
import './styles/tokens.css'
import { applyTheme } from './theme/useTheme'

async function start(): Promise<void> {
  // ?scenario=slow|error|broken|empty|off reaches a state from a link.
  const wanted = new URLSearchParams(location.search).get('scenario')
  if (backend === 'fake' && wanted) {
    setScenario({
      slow: wanted === 'slow',
      empty: wanted === 'empty',
      fail: wanted === 'error' ? 'once' : wanted === 'broken' ? 'always' : 'off',
    })
  }
  const app = createApp(App).use(createPinia()).use(i18n).use(ElementPlus)
  applyTheme()
  const session = useSession()
  api.auth.onExpired(() => {
    session.expire()
    const from = router.currentRoute.value
    if (from.path !== '/login' && !from.meta.public) void router.push({ path: '/login', query: { next: from.fullPath } })
  })
  await session.restore()
  app.use(router).mount('#app')
}

void start()
