import ElementPlus from 'element-plus'
import 'element-plus/dist/index.css'
import 'element-plus/theme-chalk/dark/css-vars.css'
import { createPinia } from 'pinia'
import { createApp } from 'vue'
import { setScenario } from '@/api/fake/scenario'
import { backend } from '@/api'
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
  await useSession().restore()
  app.use(router).mount('#app')
}

void start()
