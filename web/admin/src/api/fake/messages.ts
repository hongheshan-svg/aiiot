// The demo's message streams: a toy's conversation and a DTU polling a meter.
import { requestContext } from '../context'
import type { Device, DeviceMessage, Product, WatchEvent } from '../types'

type Step = [number, Omit<DeviceMessage, 'at'>]

function conversation(content: boolean): Step[] {
  const zh = requestContext.locale === 'zh-CN'
  const said = (text: string) => (content ? text : `[${[...text].length} characters]`)
  const question = zh ? '给我讲个小熊的故事' : 'Tell me a story about a bear'
  const reply = zh ? '从前有一只爱数星星的小熊。' : 'Once there was a bear who counted stars.'
  const sound = (direction: 'up' | 'down', frames: number): Step => [
    700,
    { direction, transport: 'websocket', kind: 'audio', name: 'audio', size: frames * 120, audio: { frames, bytes: frames * 120, duration_ms: frames * 60 } },
  ]
  const text = (wait: number, direction: 'up' | 'down', kind: DeviceMessage['kind'], name: string, body: unknown): Step => [
    wait,
    { direction, transport: 'websocket', kind, name, size: JSON.stringify(body).length, body },
  ]
  return [
    [200, { direction: 'up', transport: 'http', kind: 'check_in', name: 'check-in', size: 412, body: { headers: { 'Device-Id': '24:58:7c:00:00:01', Authorization: '<redacted>' }, application: { version: '1.8.2' }, board: { type: 'demo-board', ssid: '<string, 8>' } } }],
    [200, { transport: 'websocket', kind: 'connect', name: 'connected', body: { protocol: 'xiaozhi', encrypted: true, language: requestContext.locale } }],
    text(300, 'up', 'hello', 'hello', { type: 'hello', version: 3, transport: 'websocket', audio_params: { format: 'opus', sample_rate: 16000, channels: 1, frame_duration: 60 } }),
    text(150, 'down', 'hello', 'hello', { type: 'hello', transport: 'websocket', audio_params: { sample_rate: 24000 } }),
    text(600, 'up', 'listen', 'listen.start', { type: 'listen', state: 'start', mode: 'auto' }),
    sound('up', 16),
    sound('up', 17),
    text(400, 'down', 'text', 'stt', { type: 'stt', text: said(question) }),
    text(500, 'down', 'tool', 'tools/call self.audio_speaker.set_volume', { method: 'tools/call', params: { name: 'self.audio_speaker.set_volume', arguments: { volume: 60 } }, id: 7 }),
    text(300, 'up', 'tool', 'result', { id: 7, result: { content: [{ type: 'text', text: 'true' }] } }),
    text(400, 'down', 'text', 'tts.start', { type: 'tts', state: 'start' }),
    text(200, 'down', 'text', 'tts.sentence_start', { type: 'tts', state: 'sentence_start', text: said(reply) }),
    sound('down', 17),
    sound('down', 16),
    sound('down', 9),
    text(300, 'down', 'text', 'tts.stop', { type: 'tts', state: 'stop' }),
  ]
}

function polling(): Step[] {
  const frame = (wait: number, direction: 'up' | 'down', hex: string, body: unknown): Step => [
    wait,
    { direction, transport: 'tcp', kind: 'frame', name: direction === 'up' ? 'answer' : 'request', size: hex.length / 2, hex, sub: '1', body },
  ]
  return [
    [200, { transport: 'tcp', kind: 'connect', name: 'connected', body: { protocol: 'dtu', encrypted: false } }],
    [200, { direction: 'up', transport: 'tcp', kind: 'hello', name: 'hello', size: 143, body: { dtu: 1, product: 'demo-gateway', serial: 'SN-DEMO-1', nonce: '<redacted>', mac: '<redacted>', fw: '2.1.0' } }],
    frame(600, 'down', '0103000000044409', { unit: 1, function: 3, address: 0, quantity: 4 }),
    frame(200, 'up', '01030808fd0000000188275a', { unit: 1, function: 3, registers: [2301, 0, 1, 34855] }),
    [100, { direction: 'up', transport: 'tcp', kind: 'property', name: 'report', sub: '1', body: { voltage: 230.1, energy: 100300 } }],
    [1500, { direction: 'up', transport: 'tcp', kind: 'control', name: 'keep-alive', size: 4, hex: 'ff48420a' }],
    frame(900, 'down', '020300000004443a', { unit: 2, function: 3, address: 0, quantity: 4 }),
    frame(300, 'up', '028302c0f1', { unit: 2, function: 3, exception: 2, meaning: 'illegal data address' }),
  ]
}

const sleep = (ms: number, signal: AbortSignal) =>
  new Promise<void>((resolve) => {
    if (signal.aborted) return resolve()
    const done = () => {
      clearTimeout(timer)
      signal.removeEventListener('abort', done)
      resolve()
    }
    const timer = setTimeout(done, ms)
    signal.addEventListener('abort', done)
  })

export async function playMessages(
  device: Device,
  product: Product,
  content: boolean,
  on: (event: WatchEvent) => void,
  signal: AbortSignal,
): Promise<void> {
  if (signal.aborted) return
  on({ type: 'watching', content, online: device.online, expires_at: new Date(Date.now() + 30 * 60_000).toISOString() })
  if (!device.online) {
    if (!signal.aborted) await new Promise((resolve) => signal.addEventListener('abort', resolve))
    return
  }
  const voice = product.capabilities.includes('voice')
  for (;;) {
    for (const [wait, message] of voice ? conversation(content) : polling()) {
      await sleep(wait, signal)
      if (signal.aborted) return
      on({ type: 'entries', items: [{ ...message, at: new Date().toISOString() }] })
    }
    await sleep(3000, signal)
    if (signal.aborted) return
  }
}
