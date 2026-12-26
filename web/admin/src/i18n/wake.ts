// The words of the wake word pages, loaded with them.
import { i18n } from '.'
import en from './locales/wake.en'
import zhCN from './locales/wake.zh-CN'

i18n.global.mergeLocaleMessage('zh-CN', { wk: zhCN })
i18n.global.mergeLocaleMessage('en', { wk: en })
