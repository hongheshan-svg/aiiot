import { createI18n } from 'vue-i18n'
import { requestContext } from '@/api/context'
import en from './locales/en'
import zhCN from './locales/zh-CN'
import scada from '@/scada/messages'

type Catalogue = Record<'zh-CN' | 'en', Record<string, unknown>>
// Each product line brings its own words, under `ws.<folder>`.
const lines = import.meta.glob<Catalogue>('../workspaces/*/messages.ts', { eager: true, import: 'default' })
const words = (tag: keyof Catalogue) =>
  Object.fromEntries(Object.entries(lines).map(([path, catalogue]) => [path.split('/').at(-2)!, catalogue[tag]]))

/** BCP 47 tags. Adding a language is adding a catalogue here and in each line. */
export const messages = { 'zh-CN': { ...zhCN, scada: scada['zh-CN'], ws: words('zh-CN') }, en: { ...en, scada: scada.en, ws: words('en') } }
export type Locale = keyof typeof messages
export const locales: { tag: Locale; label: string }[] = [
  { tag: 'zh-CN', label: '简体中文' },
  { tag: 'en', label: 'English' },
]

const STORAGE_KEY = 'aiiot.admin.locale'
const storage = typeof window === 'undefined' ? undefined : window.localStorage

export function matchLocale(wanted: string): Locale {
  return wanted.toLowerCase().startsWith('zh') ? 'zh-CN' : 'en'
}

const initial = matchLocale(storage?.getItem(STORAGE_KEY) ?? globalThis.navigator?.language ?? 'zh-CN')

export const i18n = createI18n({ legacy: false, locale: initial, fallbackLocale: 'en', messages })

function apply(tag: Locale): void {
  requestContext.locale = tag
  if (typeof document !== 'undefined') document.documentElement.lang = tag
}
apply(initial)

export function setLocale(tag: Locale): void {
  i18n.global.locale.value = tag
  storage?.setItem(STORAGE_KEY, tag)
  apply(tag)
}
