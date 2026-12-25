import { onBeforeUnmount, ref, shallowRef, watch, type WatchSource } from 'vue'
import { api } from '@/api'
import type { Command } from '../model/command'
import type { Subscription } from '../model/service'
import type { LiveFrame } from '../model/types'

/** No frame for this long and the whole screen says so, instead of looking current. */
const SILENCE_MS = 4000

/** Follows one site while the component lives. */
export function useLive(site: () => string | undefined, sources: WatchSource[], token?: () => string) {
  const frame = shallowRef<LiveFrame | null>(null)
  const commands = shallowRef<Command[]>([])
  const interrupted = ref(false)
  let subscription: Subscription | undefined
  let latest = 0
  let heard = Date.now()

  async function follow(): Promise<void> {
    const request = ++latest
    subscription?.stop()
    subscription = undefined
    frame.value = null
    heard = Date.now()
    const id = site()
    if (id === undefined) return
    const started = await api.scada.subscribe(
      id,
      (next) => {
        if (request !== latest) return
        heard = Date.now()
        interrupted.value = false
        frame.value = next
      },
      (next) => request === latest && (commands.value = next),
      token?.(),
    )
    if (request === latest) subscription = started
    else started.stop()
  }

  const watchdog = setInterval(() => (interrupted.value = !!frame.value && Date.now() - heard > SILENCE_MS), 1000)
  watch(sources, () => void follow(), { immediate: true })
  onBeforeUnmount(() => {
    latest++
    clearInterval(watchdog)
    subscription?.stop()
  })
  return { frame, commands, interrupted }
}
