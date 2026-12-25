import { computed, ref } from 'vue'
import type { Page } from '@/api/types'
import { useAsync } from './useAsync'

/** One page of a list the API pages by cursor, and the way back. */
export function useCursorPage<T>(load: (cursor: string | undefined) => Promise<Page<T>>) {
  const cursors = ref<string[]>([''])
  const state = useAsync(() => load(cursors.value[cursors.value.length - 1] || undefined))
  return {
    ...state,
    items: computed(() => state.data.value?.items ?? []),
    number: computed(() => cursors.value.length),
    hasNext: computed(() => !!state.data.value?.next_cursor),
    next() {
      const cursor = state.data.value?.next_cursor
      if (!cursor) return
      cursors.value.push(cursor)
      void state.reload()
    },
    previous() {
      if (cursors.value.length === 1) return
      cursors.value.pop()
      void state.reload()
    },
    /** From the first page again, after the filters changed. */
    restart() {
      cursors.value = ['']
      void state.reload()
    },
  }
}
