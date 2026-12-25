// The words a product line goes by, in the console's language.
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { computed, inject, type InjectionKey } from 'vue'
import { useSession } from '@/stores/session'
import type { Line } from '@/workspaces/types'

export function useLineWords() {
  const { t, te } = useI18n()
  return {
    name: (line: Line) => (line.generic ? line.categoryName : t(`ws.${line.module.id}.name`)),
    device: (line: Line) => t(`ws.${line.module.id}.device`),
    devices: (line: Line) => t(`ws.${line.module.id}.devices`),
    /** The name of one kind of hardware inside a line, such as gateway or instrument. */
    category: (line: Line, key: string): string => {
      const own = `ws.${line.module.id}.category.${key}`
      return te(own) ? t(own) : (line.info.find((c) => c.key === key)?.name ?? key)
    },
  }
}

/** A preview shows a line that the address does not name, or does not exist yet. */
export const previewLine: InjectionKey<() => Line> = Symbol('previewLine')

/** The line being shown. */
export function useCurrentLine() {
  const route = useRoute()
  const session = useSession()
  const previewed = inject(previewLine, null)
  return computed(() => previewed?.() ?? session.lines.find((l) => l.id === route.params.line))
}
