// The words of the administration pages and of device tools, loaded with the
// pages that use them: the first screen does not carry them.
import { i18n } from '.'
import en from './locales/admin.en'
import zhCN from './locales/admin.zh-CN'

i18n.global.mergeLocaleMessage('zh-CN', { adm: zhCN })
i18n.global.mergeLocaleMessage('en', { adm: en })
