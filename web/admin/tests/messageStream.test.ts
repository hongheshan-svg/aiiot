import { afterEach, describe, test, vi } from 'vitest'
import { strict as assert } from 'node:assert'
import { eventParser, HttpClient, REFRESH_KEY } from '../src/api/http/client'
import { createFakeServices } from '../src/api/fake/services'
import { requestContext } from '../src/api/context'
import { ApiError } from '../src/api/services'
import type { DeviceMessage, WatchEvent } from '../src/api/types'
import { createMessageStream, exportText, filterRows, MAX_ROWS, type Watch } from '../src/lib/messageStream'

const message = (patch: Partial<DeviceMessage>): DeviceMessage => ({ at: '2026-01-01T00:00:00.000Z', kind: 'text', ...patch })

/** A watch whose events the test sends and whose end it decides. */
function scripted() {
  const calls: { send: (e: WatchEvent) => void; close: () => void; fail: (e: unknown) => void; signal: AbortSignal }[] = []
  const watch: Watch = (send, signal) =>
    new Promise<void>((close, fail) => calls.push({ send, close, fail, signal }))
  return { calls, watch }
}
const watching: WatchEvent = { type: 'watching', content: false, online: true, expires_at: '2026-01-01T00:30:00Z' }
const audio = (at: string) =>
  message({ at, kind: 'audio', direction: 'up', audio: { frames: 10, bytes: 100, duration_ms: 600 } })

afterEach(() => vi.useRealTimers())

describe('the message stream of a device', () => {
  test('reads events in any pieces', () => {
    const got: [string, unknown][] = []
    const parse = eventParser((event, data) => got.push([event, data]))
    for (const c of ': alive\n\nevent: watching\ndata: {"a":1}\n\nevent: end\ndata: {"reason":"expired"}\n\n') parse(c)
    assert.deepEqual(got, [['watching', { a: 1 }], ['end', { reason: 'expired' }]])
  })

  test('sound is one running line, and what was skipped is told', () => {
    const { calls, watch } = scripted()
    const s = createMessageStream(watch)
    s.start()
    calls[0]!.send(watching)
    calls[0]!.send({ type: 'entries', items: [audio('2026-01-01T00:00:00Z'), message({ name: 'stt' }), audio('2026-01-01T00:00:01Z')] })
    assert.equal(s.rows.value.length, 2)
    assert.deepEqual(s.rows.value[0]!.message.audio, { frames: 20, bytes: 200, duration_ms: 1200 })
    calls[0]!.send({ type: 'entries', items: [audio('2026-01-01T00:01:00Z')] })
    calls[0]!.send({ type: 'skipped', count: 3 })
    calls[0]!.send({ type: 'skipped', count: 4 })
    assert.equal(s.rows.value.length, 4)
    assert.equal(s.rows.value[3]!.skipped, 7)
  })

  test('pausing freezes the list and keeps counting; the list is bounded', () => {
    const { calls, watch } = scripted()
    const s = createMessageStream(watch)
    s.start()
    calls[0]!.send({ type: 'entries', items: [message({ name: 'one' })] })
    s.pause(true)
    calls[0]!.send({ type: 'entries', items: Array.from({ length: MAX_ROWS + 5 }, () => message({ name: 'more' })) })
    assert.equal(s.frozen.value!.length, 1)
    assert.equal(s.held.value, MAX_ROWS + 5)
    assert.equal(s.rows.value.length, MAX_ROWS)
    s.pause(false)
    assert.equal(s.frozen.value, undefined)
  })

  test('connects again after a lost connection, not after the server said why it ended', async () => {
    vi.useFakeTimers()
    const { calls, watch } = scripted()
    const s = createMessageStream(watch)
    s.start()
    calls[0]!.send(watching)
    calls[0]!.fail(new ApiError(0, 'console.network'))
    await vi.advanceTimersByTimeAsync(0)
    assert.equal(s.state.value, 'retrying')
    await vi.advanceTimersByTimeAsync(1000)
    assert.equal(calls.length, 2)
    calls[1]!.send({ type: 'end', reason: 'server' })
    calls[1]!.close()
    await vi.advanceTimersByTimeAsync(20_000)
    assert.equal(calls.length, 3)
    calls[2]!.send({ type: 'end', reason: 'device_changed' })
    calls[2]!.close()
    await vi.advanceTimersByTimeAsync(20_000)
    assert.equal(calls.length, 3)
    assert.equal(s.state.value, 'ended')
    assert.equal(s.ended.value, 'device_changed')

    s.start()
    calls[3]!.fail(new ApiError(403, 'admin.permission_denied'))
    await vi.advanceTimersByTimeAsync(20_000)
    assert.equal(calls.length, 4)
    assert.equal(s.state.value, 'ended')
  })

  test('stopping ends the watch and what follows is ignored', async () => {
    const { calls, watch } = scripted()
    const s = createMessageStream(watch)
    s.start()
    s.stop()
    assert.equal(calls[0]!.signal.aborted, true)
    calls[0]!.send({ type: 'entries', items: [message({})] })
    calls[0]!.close()
    assert.equal(s.rows.value.length, 0)
    assert.equal(s.state.value, 'idle')
  })

  test('filters and the export', () => {
    const rows = [
      { id: 1, message: message({ direction: 'up' as const, body: { state: 'start' } }) },
      { id: 2, message: message({ direction: 'down' as const, kind: 'frame' as const, hex: '0103' }) },
      { id: 3, message: message({}), skipped: 2 },
    ]
    const by = (f: object) => filterRows(rows, { direction: '', kinds: [], search: '', ...f }).map((r) => r.id)
    assert.deepEqual(by({}), [1, 2, 3])
    assert.deepEqual(by({ direction: 'up' }), [1])
    assert.deepEqual(by({ kinds: ['frame'] }), [2])
    assert.deepEqual(by({ search: 'START' }), [1])
    const file = JSON.parse(exportText(rows, 'note', false))
    assert.equal(file.note, 'note')
    assert.equal(file.conversation_content_included, false)
    assert.deepEqual(file.items[2], { skipped: 2 })
  })

  test('the token goes in a header, never in the address', async () => {
    const seen: { url: string; auth: string }[] = []
    const json = (value: unknown, status = 200) => new Response(JSON.stringify(value), { status })
    let tokens = 0
    const client = new HttpClient({
      storage: { getItem: (k) => (k === REFRESH_KEY ? 'refresh' : null), setItem: () => {}, removeItem: () => {} },
      fetch: async (input, init) => {
        const url = String(input)
        if (url.endsWith('/auth/refresh')) return json({ access_token: `t${++tokens}`, refresh_token: 'refresh', expires_in: 900, account: { role: 'operator' } })
        const auth = new Headers(init?.headers).get('Authorization')!
        seen.push({ url, auth })
        if (seen.length === 1) return json({ code: 'auth.token_expired', status: 401 }, 401)
        return new Response('event: watching\ndata: {"online":true}\n\n')
      },
    })
    const got: string[] = []
    await client.stream('/devices/d/messages', (event) => got.push(event), new AbortController().signal)
    assert.deepEqual(got, ['watching'])
    assert.deepEqual(seen.map((s) => s.auth), ['Bearer t1', 'Bearer t2'])
    assert.ok(seen.every((s) => !s.url.includes('t1') && !s.url.includes('?')))
  })

  test('the demo plays a conversation and a DTU', async () => {
    requestContext.tenantId = 'ten-1'
    const api = createFakeServices({ delay: 0 })
    await api.auth.login('admin', 'demo')
    for (const [id, wanted] of [['toy-1', 'text'], ['gw-1', 'frame']] as const) {
      const got: WatchEvent[] = []
      const run = new AbortController()
      const done = api.devices.watch(id, (e) => got.push(e), run.signal)
      await vi.waitFor(() => assert.ok(got.some((e) => e.type === 'entries' && e.items.some((m) => m.kind === wanted)), id), 10_000)
      run.abort()
      await done
      assert.equal(got[0]!.type, 'watching')
    }
  })
})

describe('what a watch may not show', () => {
  test('a second watching event changes what is shown and keeps the rows', () => {
    const { calls, watch } = scripted()
    const s = createMessageStream(watch)
    s.start()
    calls[0]!.send({ ...watching, content: true })
    calls[0]!.send({ type: 'entries', items: [message({ name: 'stt' })] })
    calls[0]!.send({ ...watching, content: false, withheld: 'owner_disabled' })
    assert.equal(s.withheld.value, 'owner_disabled')
    assert.equal(s.content.value, false)
    // What is on the screen was said while it could be read.
    assert.equal(s.included.value, true)
    assert.equal(s.rows.value.length, 1)
    s.clear()
    assert.equal(s.included.value, false)
    calls[0]!.send(watching)
    assert.equal(s.withheld.value, undefined)
    s.stop()
  })

  test('a node at its limit is told', () => {
    const { calls, watch } = scripted()
    const s = createMessageStream(watch)
    s.start()
    calls[0]!.send(watching)
    assert.equal(s.limited.value, false)
    calls[0]!.send({ type: 'entries', items: [message({ kind: 'error', name: 'not_captured' })] })
    assert.equal(s.limited.value, true)
    s.stop()
  })
})
