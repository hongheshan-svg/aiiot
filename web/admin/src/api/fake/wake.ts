// The demo's wake words: models in every state, three weeks of counts and a few
// recordings. The first toy product has all of it, the others nothing yet, which
// is how a server with no consent text looks. Loaded when first used.
import { ApiError } from '../services'
import type { Id } from '../types'
import type { RecordingCounts, WakeModel, WakeSample, WakeService, WakeSettings, WakeStatRow, WakeWord } from '../wake'
import type { OperationsHost } from './operations'
import { ago, random } from './seed'

const MAX_SIZE = 16 * 1024 * 1024
const SAMPLES = 37

export interface WakeHost extends OperationsHost {
  delay: number
}

interface State {
  words: WakeWord[]
  settings: WakeSettings
  rows: WakeStatRow[]
  counts: RecordingCounts
  samples: WakeSample[]
}

export function createFakeWake(host: WakeHost): WakeService {
  const states = new Map<Id, State>()
  const need = (code: string) => {
    if (!host.can(code)) throw new ApiError(403, 'admin.permission_denied')
  }
  const reading = <T>(key: string, permission: string, run: () => T) => host.read(key, () => (need(permission), structuredClone(run())))
  const writing = <T>(key: string, permission: string, run: () => T) => host.write(key, () => (need(permission), structuredClone(run())))

  function state(productId: Id): State {
    const key = `${host.data().tenant.id}/${productId}`
    let found = states.get(key)
    if (!found) states.set(key, (found = productId === 'toy' ? seeded() : empty()))
    return found
  }
  const everyWord = () => [...states.values()].flatMap((s) => s.words)
  const word = (id: Id): WakeWord => {
    const w = everyWord().find((x) => x.id === id)
    if (!w) throw new ApiError(404, 'wake_word.not_found')
    return w
  }
  function model(id: Id): { model: WakeModel; state: State } {
    for (const s of states.values()) {
      const found = s.words.flatMap((w) => w.models).find((m) => m.id === id)
      if (found) return { model: found, state: s }
    }
    throw new ApiError(404, 'wake_model.not_found')
  }
  const invalid = (field: string, code: string) => new ApiError(422, 'request.validation_failed', [{ field, code }])

  return {
    words: (id) => reading('wake.words', 'product.read', () => state(id).words),
    addWord: (id, input) =>
      writing('wake.word.add', 'product.manage', () => {
        const s = state(id)
        const text = input.text.trim()
        if (!text) throw invalid('text', 'required')
        if (s.words.some((w) => w.text === text)) throw new ApiError(409, 'wake_word.exists')
        const made: WakeWord = { id: host.newId('ww'), product_id: id, text, language: input.language, status: 'active', models: [], created_at: ago(0) }
        s.words.push(made)
        return made
      }),
    setWordStatus: (id, status) => writing('wake.word', 'product.manage', () => Object.assign(word(id), { status })),
    addModel: (id, input) =>
      writing('wake.model.add', 'firmware.manage', () => {
        const w = word(id)
        if (w.models.some((m) => m.version === input.version && m.chip === input.chip)) throw new ApiError(409, 'wake_model.exists')
        const made: WakeModel = {
          id: host.newId('wm'), wake_word_id: id, version: input.version, engine: input.engine, chip: input.chip, notes: input.notes ?? '',
          state: 'draft', size: 0, sha256: '', created_at: ago(0), updated_at: ago(0),
        }
        w.models.unshift(made)
        return made
      }),
    async uploadModel(id, file, control = {}) {
      need('firmware.manage')
      for (let step = 1; step <= 10; step++) {
        await new Promise((resolve) => setTimeout(resolve, host.delay))
        if (control.signal?.aborted) throw new ApiError(0, 'console.cancelled')
        control.onProgress?.(step / 10)
      }
      return writing('wake.model.file', 'firmware.manage', () => {
        const found = model(id).model
        if (found.state !== 'draft') throw new ApiError(409, 'wake_model.wrong_state')
        if (file.size > MAX_SIZE) throw new ApiError(413, 'upload.too_large')
        return Object.assign(found, { size: file.size, sha256: 'd'.repeat(64), updated_at: ago(0) })
      })
    },
    updateModel: (id, patch) =>
      writing('wake.model', 'firmware.manage', () => {
        const { model: m, state: s } = model(id)
        if (patch.state === 'released') {
          if (m.state !== 'draft') throw new ApiError(409, 'wake_model.wrong_state')
          if (!m.size) throw new ApiError(409, 'wake_model.no_file')
        }
        if (patch.state === 'withdrawn') {
          if (m.state === 'withdrawn') throw new ApiError(409, 'wake_model.wrong_state')
          if (s.settings.model_id === id) throw new ApiError(409, 'wake_model.in_use')
        }
        return Object.assign(m, patch, { updated_at: ago(0) })
      }),

    settings: (id) => reading('wake.settings', 'product.read', () => state(id).settings),
    setSettings: (id, settings) =>
      writing('wake.settings.set', 'product.manage', () => {
        const s = state(id)
        const chosen = s.words.flatMap((w) => w.models).find((m) => m.id === settings.model_id)
        if (settings.model_id && chosen?.state !== 'released') throw invalid('model_id', 'not_allowed')
        s.settings = { ...settings }
        return s.settings
      }),

    statistics: (id, range) =>
      reading('wake.statistics', 'usage.read', () => {
        const to = range.to || ago(0).slice(0, 10)
        const from = range.from || ago(60 * 24 * 29).slice(0, 10)
        const items = state(id).rows.filter((r) => r.day >= from && r.day <= to)
        const totals = { wakes: 0, followed_by_speech: 0, followed_by_nothing: 0, second_check_accepted: 0, second_check_rejected: 0, second_check_failed: 0 }
        for (const row of items) for (const key of Object.keys(totals) as (keyof typeof totals)[]) totals[key] += row[key]
        return { from, to, items, totals }
      }),

    recordingCounts: (id) => reading('wake.recordings', 'product.read', () => state(id).counts),
    samples: (id, cursor) =>
      reading('wake.samples', 'wake_recording.export', () => {
        const all = state(id).samples
        const start = Number(cursor ?? 0)
        return { items: all.slice(start, start + 20), next_cursor: start + 20 < all.length ? String(start + 20) : '' }
      }),
    sample: (id) =>
      reading('wake.sample', 'wake_recording.export', () => {
        const found = [...states.values()].flatMap((s) => s.samples).find((x) => x.id === id)
        if (!found) throw new ApiError(404, 'wake_sample.not_found')
        return { ...found, audio: silence() }
      }),
  }
}

/** A tenth of a second of silence, as base64 of a WAV file. */
function silence(): string {
  const samples = 1600
  const bytes = new Uint8Array(44 + samples * 2)
  const view = new DataView(bytes.buffer)
  const text = (at: number, value: string) => [...value].forEach((c, i) => view.setUint8(at + i, c.charCodeAt(0)))
  text(0, 'RIFF')
  view.setUint32(4, 36 + samples * 2, true)
  text(8, 'WAVEfmt ')
  view.setUint32(16, 16, true)
  view.setUint16(20, 1, true)
  view.setUint16(22, 1, true)
  view.setUint32(24, 16000, true)
  view.setUint32(28, 32000, true)
  view.setUint16(32, 2, true)
  view.setUint16(34, 16, true)
  text(36, 'data')
  view.setUint32(40, samples * 2, true)
  return btoa(String.fromCharCode(...bytes))
}

const empty = (): State => ({
  words: [], settings: { model_id: null, sensitivity: 'medium', second_check: false }, rows: [],
  counts: { consenting_devices: 0, second_check_devices: 0, recordings: 0, bytes: 0 }, samples: [],
})

function seeded(): State {
  const model = (id: string, wake_word_id: string, version: string, engine: string, state: WakeModel['state'], notes: string, days: number): WakeModel => ({
    id, wake_word_id, version, engine, chip: 'esp32s3', notes, state, size: notes === '' ? 0 : 61_440,
    sha256: notes === '' ? '' : id.length.toString(16).padStart(64, 'a'), created_at: ago(60 * 24 * days), updated_at: ago(60 * 24 * (days - 1)),
  })
  const words: WakeWord[] = [
    {
      id: 'ww-1', product_id: 'toy', text: '你好小伴', language: 'zh-CN', status: 'active', created_at: ago(60 * 24 * 90),
      models: [
        model('wm-4', 'ww-1', '1.3', 'microwakeword', 'draft', '', 2),
        model('wm-3', 'ww-1', '1.2', 'microwakeword', 'released', 'trained on synthetic voices; not measured on children', 12),
        model('wm-2', 'ww-1', '1.1', 'multinet_assets', 'released', 'assets pack for bread-compact-wifi', 40),
        model('wm-1', 'ww-1', '1.0', 'microwakeword', 'withdrawn', 'too many false wake-ups', 80),
      ],
    },
    { id: 'ww-2', product_id: 'toy', text: 'Hey Buddy', language: 'en-US', status: 'retired', models: [], created_at: ago(60 * 24 * 60) },
  ]
  const rows: WakeStatRow[] = []
  const roll = random(7)
  for (let day = 20; day >= 0; day--) {
    for (const [model_version, firmware_version, sensitivity, base] of [['1.2', '2.6.1', 'medium', 90], ['1.1', '2.6.1', 'medium', 25], ['1.2', '2.7.0', 'high', 6]] as const) {
      const wakes = Math.round(base * (0.6 + roll() * 0.8))
      const nothing = Math.round(wakes * (sensitivity === 'high' ? 0.3 : 0.14) * (0.5 + roll()))
      const checked = Math.round(wakes * 0.3)
      const rejected = Math.round(checked * 0.12)
      const failed = Math.round(checked * 0.05)
      rows.push({
        day: ago(60 * 24 * day).slice(0, 10), model_version, firmware_version, sensitivity, wakes,
        followed_by_speech: wakes - nothing, followed_by_nothing: nothing,
        second_check_accepted: checked - rejected - failed, second_check_rejected: rejected, second_check_failed: failed,
      })
    }
  }
  const samples = Array.from({ length: SAMPLES }, (_, i): WakeSample => ({
    id: `ws-${i + 1}`, language: 'zh-CN', model_version: i % 3 ? '1.2' : '1.1', sensitivity: 'medium', duration_ms: 2000,
    created_at: ago(60 * 24 * (i % 20) + i), expires_at: ago(-60 * 24 * (160 - (i % 20))),
  }))
  return {
    words,
    settings: { model_id: 'wm-3', sensitivity: 'medium', second_check: true },
    rows,
    counts: { consenting_devices: 3, second_check_devices: 5, recordings: SAMPLES, bytes: SAMPLES * 64_044 },
    samples,
  }
}
