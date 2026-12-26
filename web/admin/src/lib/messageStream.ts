// The live message stream of a device as the console holds it: it keeps the
// watch going, merges sound into one running line and keeps what is paused.
import { ref, shallowRef } from 'vue'
import { ApiError } from '@/api/services'
import type { DeviceMessage, MessageKind, WatchEndReason, WatchEvent } from '@/api/types'

/** How many rows the console holds; the oldest go. */
export const MAX_ROWS = 1000
/** Sound that follows within this is the same run. */
const AUDIO_GAP_MS = 2500
const RETRY_MS = [1000, 2000, 4000, 8000, 15000]

export interface MessageRow {
  id: number
  message: DeviceMessage
  /** Entries lost here, instead of a message. */
  skipped?: number
}

export type WatchState = 'idle' | 'connecting' | 'watching' | 'retrying' | 'ended'

export type Watch = (on: (event: WatchEvent) => void, signal: AbortSignal) => Promise<void>

export function createMessageStream(watch: Watch) {
  const state = ref<WatchState>('idle')
  const content = ref(true)
  /** Why what was said is hidden even from who may read it. */
  const withheld = ref<'owner_disabled'>()
  /** Some row on the screen may hold what was said. */
  const included = ref(false)
  /** A gateway node has no room to capture this device. */
  const limited = ref(false)
  const online = ref<boolean>()
  const expiresAt = ref('')
  const ended = ref<WatchEndReason>()
  const error = shallowRef<ApiError>()
  const rows = shallowRef<MessageRow[]>([])
  /** What was shown when the list was paused. */
  const frozen = shallowRef<MessageRow[]>()
  const held = ref(0)

  let sequence = 0
  let run: AbortController | undefined
  let timer: ReturnType<typeof setTimeout> | undefined

  function add(list: MessageRow[], row: Omit<MessageRow, 'id'>): void {
    const audio = row.message.audio
    if (audio) {
      for (let i = list.length - 1; i >= 0 && i >= list.length - 20; i--) {
        const last = list[i]!
        const m = last.message
        if (!m.audio || m.direction !== row.message.direction || m.sub !== row.message.sub) continue
        if (Date.parse(row.message.at) - Date.parse(m.at) > AUDIO_GAP_MS) break
        const total = {
          frames: m.audio.frames + audio.frames,
          bytes: m.audio.bytes + audio.bytes,
          duration_ms: m.audio.duration_ms + audio.duration_ms,
        }
        list[i] = { ...last, message: { ...row.message, audio: total, size: total.bytes } }
        return
      }
    }
    list.push({ ...row, id: ++sequence })
    if (frozen.value) held.value++
  }

  function receive(event: WatchEvent): void {
    switch (event.type) {
      case 'watching':
        state.value = 'watching'
        content.value = event.content
        withheld.value = event.withheld
        included.value ||= event.content
        online.value = event.online
        expiresAt.value = event.expires_at
        error.value = undefined
        break
      case 'entries': {
        const next = [...rows.value]
        for (const message of event.items) {
          add(next, { message })
          if (message.kind === 'error' && message.name === 'not_captured') limited.value = true
          if (message.kind === 'connect') online.value = true
          if (message.kind === 'disconnect') online.value = false
        }
        rows.value = next.slice(-MAX_ROWS)
        break
      }
      case 'skipped': {
        const next = [...rows.value]
        const last = next.at(-1)
        if (last?.skipped) next[next.length - 1] = { ...last, skipped: last.skipped + event.count }
        else add(next, { message: { at: new Date().toISOString(), kind: 'error' }, skipped: event.count })
        rows.value = next.slice(-MAX_ROWS)
        break
      }
      case 'end':
        ended.value = event.reason
        break
    }
  }

  async function connect(mine: AbortController, attempt: number): Promise<void> {
    ended.value = undefined
    limited.value = false
    let watched = false
    let failure: unknown
    try {
      await watch((event) => {
        if (mine.signal.aborted) return
        watched ||= event.type === 'watching'
        receive(event)
      }, mine.signal)
    } catch (e) {
      failure = e
    }
    if (mine.signal.aborted) return
    const refused = failure instanceof ApiError && failure.status >= 400 && failure.status < 500
    // What the server ended on purpose stays ended; a lost connection does not.
    const reason = ended.value as WatchEndReason | undefined
    if (refused || (reason && reason !== 'server')) {
      error.value = refused ? (failure as ApiError) : undefined
      state.value = 'ended'
      return
    }
    error.value = failure instanceof ApiError ? failure : undefined
    state.value = 'retrying'
    const next = watched ? 0 : attempt
    timer = setTimeout(() => void connect(mine, next + 1), RETRY_MS[Math.min(next, RETRY_MS.length - 1)])
  }

  function stop(): void {
    clearTimeout(timer)
    run?.abort()
    run = undefined
    if (state.value !== 'ended') state.value = 'idle'
  }

  function start(): void {
    stop()
    run = new AbortController()
    state.value = 'connecting'
    error.value = undefined
    void connect(run, 0)
  }

  function stopped(): void {
    stop()
    state.value = 'idle'
    ended.value = undefined
    error.value = undefined
  }

  function pause(on: boolean): void {
    frozen.value = on ? rows.value : undefined
    held.value = 0
  }

  function clear(): void {
    rows.value = []
    included.value = state.value === 'watching' && content.value
    limited.value = false
    if (frozen.value) frozen.value = []
    held.value = 0
  }

  return { state, content, withheld, included, limited, online, expiresAt, ended, error, rows, frozen, held, start, stop: stopped, pause, clear }
}

export interface MessageFilter {
  direction: '' | 'up' | 'down'
  kinds: MessageKind[]
  search: string
}

/** Everything of a message that the search looks through. */
export function messageText(m: DeviceMessage): string {
  return [m.kind, m.name, m.transport, m.sub, m.hex, m.body === undefined ? '' : JSON.stringify(m.body)].join(' ').toLowerCase()
}

export function filterRows(rows: MessageRow[], f: MessageFilter): MessageRow[] {
  const needle = f.search.trim().toLowerCase()
  if (!needle && !f.direction && !f.kinds.length) return rows
  return rows.filter(
    (r) =>
      !r.skipped &&
      (!f.direction || r.message.direction === f.direction) &&
      (!f.kinds.length || f.kinds.includes(r.message.kind)) &&
      (!needle || messageText(r.message).includes(needle)),
  )
}

/** The file that the export makes: what is on the screen, with a note. */
export function exportText(rows: MessageRow[], note: string, content: boolean): string {
  const items = rows.map((r) => (r.skipped ? { skipped: r.skipped } : r.message))
  return JSON.stringify({ note, conversation_content_included: content, items }, null, 2)
}
