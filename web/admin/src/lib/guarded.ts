// A deletion that the server may ask to have confirmed by typing the device
// key: when somebody holds the device, what is theirs goes with it.
import { ApiError } from '@/api/services'
import { idempotencyKey } from '@/api/http/client'

export interface Guarded<T> {
  /** True once the device key has to be typed. */
  needsKey(): boolean
  /** Whether the button may be pressed with what has been typed. */
  ready(typed: string): boolean
  /**
   * Sends it. `held` means the server says somebody holds the device and the key
   * has to be typed: nothing has happened.
   */
  submit(typed: string): Promise<{ held: true } | { held: false; result: T }>
}

export function guarded<T>(
  deviceKey: string,
  knownHeld: boolean,
  run: (confirm: string | undefined, attempt: string) => Promise<T>,
): Guarded<T> {
  let needsKey = knownHeld
  // A repeat of the same request is not a second one; another body is.
  let last = { confirm: '' as string | undefined, attempt: '' }
  return {
    needsKey: () => needsKey,
    ready: (typed) => !needsKey || typed === deviceKey,
    async submit(typed) {
      if (needsKey && typed !== deviceKey) return { held: true }
      const confirm = needsKey ? typed : undefined
      if (!last.attempt || last.confirm !== confirm) last = { confirm, attempt: idempotencyKey() }
      try {
        return { held: false, result: await run(confirm, last.attempt) }
      } catch (e) {
        if (needsKey || !(e instanceof ApiError) || e.code !== 'device.bound') throw e
        needsKey = true
        return { held: true }
      }
    },
  }
}
