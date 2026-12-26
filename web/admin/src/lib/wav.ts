// Recordings are sent as 16 kHz mono WAV, which every server can read without a
// codec; the browser does the decoding and resampling.

export const RECORD_RATE = 16_000
/** The server refuses more. */
export const MAX_SECONDS = 30

/** A WAV file of 16-bit mono samples in [-1, 1]. */
export function encodeWav(samples: Float32Array, rate: number): Uint8Array {
  const out = new Uint8Array(44 + samples.length * 2)
  const view = new DataView(out.buffer)
  const text = (at: number, value: string) => {
    for (let i = 0; i < value.length; i++) out[at + i] = value.charCodeAt(i)
  }
  text(0, 'RIFF')
  view.setUint32(4, out.length - 8, true)
  text(8, 'WAVEfmt ')
  view.setUint32(16, 16, true)
  view.setUint16(20, 1, true)
  view.setUint16(22, 1, true)
  view.setUint32(24, rate, true)
  view.setUint32(28, rate * 2, true)
  view.setUint16(32, 2, true)
  view.setUint16(34, 16, true)
  text(36, 'data')
  view.setUint32(40, samples.length * 2, true)
  for (let i = 0; i < samples.length; i++) {
    const s = Math.max(-1, Math.min(1, samples[i]!))
    view.setInt16(44 + i * 2, Math.round(s * (s < 0 ? 0x8000 : 0x7fff)), true)
  }
  return out
}

export function base64(bytes: Uint8Array): string {
  let text = ''
  for (let i = 0; i < bytes.length; i += 0x8000) text += String.fromCharCode(...bytes.subarray(i, i + 0x8000))
  return btoa(text)
}

async function toBase64Wav(recorded: Blob): Promise<string> {
  const context = new AudioContext()
  try {
    const decoded = await context.decodeAudioData(await recorded.arrayBuffer())
    const seconds = Math.min(decoded.duration, MAX_SECONDS)
    const offline = new OfflineAudioContext(1, Math.max(1, Math.floor(seconds * RECORD_RATE)), RECORD_RATE)
    const source = offline.createBufferSource()
    source.buffer = decoded
    source.connect(offline.destination)
    source.start()
    return base64(encodeWav((await offline.startRendering()).getChannelData(0), RECORD_RATE))
  } finally {
    await context.close()
  }
}

/**
 * Starts recording from the microphone, which asks the user. `stop` ends it and
 * answers the recording; the microphone is released either way.
 */
export async function record(): Promise<{ stop: () => Promise<string> }> {
  const stream = await navigator.mediaDevices.getUserMedia({ audio: true })
  const release = () => stream.getTracks().forEach((t) => t.stop())
  try {
    const recorder = new MediaRecorder(stream)
    const parts: Blob[] = []
    recorder.ondataavailable = (e) => parts.push(e.data)
    const stopped = new Promise<void>((resolve) => (recorder.onstop = () => resolve()))
    recorder.start()
    const limit = setTimeout(() => recorder.state === 'recording' && recorder.stop(), MAX_SECONDS * 1000)
    return {
      async stop() {
        clearTimeout(limit)
        if (recorder.state === 'recording') recorder.stop()
        await stopped
        release()
        return toBase64Wav(new Blob(parts, { type: recorder.mimeType }))
      },
    }
  } catch (e) {
    release()
    throw e
  }
}
