import { computed, ref, watchEffect } from 'vue'
import { brandVariables, DEFAULT_PRIMARY, DEFAULT_SECONDARY } from './brand'

export type ThemeChoice = 'system' | 'light' | 'dark'

const STORAGE_KEY = 'aiiot.admin.theme'
// Absent in unit tests, which load modules without a browser.
const media = globalThis.window?.matchMedia('(prefers-color-scheme: dark)')

const systemDark = ref(media?.matches ?? false)
media?.addEventListener('change', (e) => (systemDark.value = e.matches))

export const themeChoice = ref<ThemeChoice>((globalThis.localStorage?.getItem(STORAGE_KEY) as ThemeChoice) || 'system')
export const brandColors = ref({ primary: DEFAULT_PRIMARY, secondary: DEFAULT_SECONDARY })
export const isDark = computed(() =>
  themeChoice.value === 'system' ? systemDark.value : themeChoice.value === 'dark',
)

export function applyTheme(): void {
  watchEffect(() => {
    const root = document.documentElement
    root.classList.toggle('dark', isDark.value)
    const vars = brandVariables(brandColors.value.primary, brandColors.value.secondary, isDark.value)
    for (const [name, value] of Object.entries(vars)) root.style.setProperty(name, value)
  })
  watchEffect(() => localStorage.setItem(STORAGE_KEY, themeChoice.value))
}
