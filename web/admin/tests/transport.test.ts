import { describe, expect, test } from 'vitest'
import { transportChoice } from '../src/derive/transport'
import { messages } from '../src/i18n'
import type { Product, ProtocolAdapter } from '../src/api/types'

const toy = (value?: Record<string, unknown>) =>
  ({ protocol: 'xiaozhi', protocol_config: value ? { kind: 'raw', value } : null }) as Pick<Product, 'protocol' | 'protocol_config'>

const adapter = (unserved?: string[]) =>
  ({ id: 'xiaozhi', traits: { transports: ['http', 'websocket', 'mqtt', 'udp'], unserved_transports: unserved } }) as unknown as ProtocolAdapter

describe('the choice of how toys connect', () => {
  test('is offered for the toy line only, with the WebSocket as the default', () => {
    expect(transportChoice(toy(), adapter())?.current).toBe('websocket')
    expect(transportChoice(toy({ transport: 'mqtt' }), adapter())?.current).toBe('mqtt')
    expect(transportChoice({ protocol: 'dtu', protocol_config: null }, adapter())).toBeNull()
  })

  test('says when no node serves MQTT', () => {
    expect(transportChoice(toy(), adapter())?.unserved).toBe(false)
    expect(transportChoice(toy(), adapter(['mqtt']))?.unserved).toBe(true)
  })

  test('keeps the rest of the configuration', () => {
    expect(transportChoice(toy({ other: 1 }), adapter())?.patch('mqtt')).toEqual({ protocol_config: { other: 1, transport: 'mqtt' } })
  })

  test('has its words in both languages', () => {
    for (const locale of ['zh-CN', 'en'] as const) {
      const words = (messages[locale] as unknown as { product: { transport: Record<string, unknown> } }).product.transport
      for (const key of ['label', 'websocket', 'mqtt', 'websocketHelp', 'mqttHelp', 'nextStart', 'unserved']) {
        expect(words[key], `${locale} ${key}`).toBeTypeOf('string')
      }
    }
  })
})
