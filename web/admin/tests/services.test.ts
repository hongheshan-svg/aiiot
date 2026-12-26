import { describe, expect, it } from 'vitest'
import type { ServiceProvider } from '@/api/admin'
import { blankValues, buildConfig, localized } from '@/lib/serviceForm'
import { base64, encodeWav } from '@/lib/wav'

const name = { 'zh-CN': '名', 'en-US': 'Name' }
const field = (id: string, type: ServiceProvider['fields'][number]['type'], more: object = {}) =>
  ({ id, type, secret: false, required: false, name, ...more })
const provider: ServiceProvider = {
  name: 'p', title: name, purpose: name, testable: true,
  fields: [
    field('url', 'url', { required: true }), field('n', 'integer'), field('t', 'number'), field('on', 'boolean', { default: true }),
    field('extra', 'object'), field('secret', 'string', { secret: true }),
  ],
}

describe('the form of a provider', () => {
  it('sends what was typed with its type, and leaves defaults out', () => {
    const values = blankValues(provider)
    expect(values).toEqual({ url: '', n: '', t: '', on: true, extra: '' })
    Object.assign(values, { url: ' https://example.com ', n: '12', t: '0.5', extra: '{"a":1}' })
    expect(buildConfig(provider, values)).toEqual({ config: { url: 'https://example.com', n: 12, t: 0.5, extra: { a: 1 } }, errors: {} })
    values.on = false
    expect(buildConfig(provider, values).config.on).toBe(false)
  })
  it('says what is missing or malformed', () => {
    const values = { ...blankValues(provider), n: '1.5', t: 'x', extra: '[1]' }
    expect(buildConfig(provider, values).errors).toEqual({ url: 'required', n: 'invalid_format', t: 'invalid_format', extra: 'invalid_format' })
  })
  it('never sends the secret as a setting', () => {
    expect(buildConfig(provider, { url: 'https://a', secret: 'key' }).config).not.toHaveProperty('secret')
  })
  it('falls back to a text in another variety, then English', () => {
    expect(localized(name, 'en')).toBe('Name')
    expect(localized(name, 'zh-TW')).toBe('名')
    expect(localized(name, 'fr-FR')).toBe('Name')
  })
})

describe('a recording', () => {
  it('is a 16-bit mono WAV file', () => {
    const wav = encodeWav(new Float32Array([0, 1, -1, 2]), 16_000)
    const view = new DataView(wav.buffer)
    expect(String.fromCharCode(...wav.subarray(0, 4), ...wav.subarray(8, 12))).toBe('RIFFWAVE')
    expect([view.getUint16(22, true), view.getUint32(24, true), view.getUint32(40, true)]).toEqual([1, 16_000, 8])
    expect([view.getInt16(46, true), view.getInt16(48, true), view.getInt16(50, true)]).toEqual([32767, -32768, 32767])
    expect(atob(base64(wav))).toHaveLength(52)
  })
})
