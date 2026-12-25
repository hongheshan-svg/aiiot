// Reading a live page again while somebody looks at it.
import { onBeforeUnmount, onMounted } from 'vue'

export interface Page {
  hidden: boolean
  addEventListener(type: 'visibilitychange', listener: () => void): void
  removeEventListener(type: 'visibilitychange', listener: () => void): void
}

/**
 * Runs `run` every `ms` while the page is visible, and once when it becomes
 * visible again. Never two at a time. Returns what stops it.
 */
export function startRefreshing(run: () => unknown, ms: number, page: Page): () => void {
  let busy = false
  const tick = async () => {
    if (busy || page.hidden) return
    busy = true
    try {
      await run()
    } catch {
      // What is on screen stays; the next round tries again.
    } finally {
      busy = false
    }
  }
  const shown = () => void tick()
  const timer = setInterval(shown, ms)
  page.addEventListener('visibilitychange', shown)
  return () => {
    clearInterval(timer)
    page.removeEventListener('visibilitychange', shown)
  }
}

export function useAutoRefresh(run: () => unknown, ms: number): void {
  let stop = () => {}
  onMounted(() => (stop = startRefreshing(run, ms, document)))
  onBeforeUnmount(() => stop())
}

export const DEVICE_REFRESH_MS = 5000
export const ALARM_REFRESH_MS = 10_000
