// The words of the live message stream, loaded with the tab that shows it.
import { i18n } from '.'
import en from './locales/stream.en'
import zhCN from './locales/stream.zh-CN'

i18n.global.mergeLocaleMessage('zh-CN', { msg: zhCN })
i18n.global.mergeLocaleMessage('en', { msg: en })
