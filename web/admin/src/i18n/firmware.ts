// The words of the firmware pages, loaded with them.
import { i18n } from '.'
import en from './locales/firmware.en'
import zhCN from './locales/firmware.zh-CN'

i18n.global.mergeLocaleMessage('zh-CN', { fw: zhCN })
i18n.global.mergeLocaleMessage('en', { fw: en })
