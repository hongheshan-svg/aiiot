// How the toys of a product connect: the one setting of protocol_config that
// the toy line has.
import type { Product, ProtocolAdapter } from '@/api/types'

export type ToyTransport = 'websocket' | 'mqtt'

export function transportChoice(product: Pick<Product, 'protocol' | 'protocol_config'>, adapter?: ProtocolAdapter) {
  if (product.protocol !== 'xiaozhi') return null
  const value = product.protocol_config?.kind === 'raw' ? product.protocol_config.value : {}
  return {
    current: (value.transport === 'mqtt' ? 'mqtt' : 'websocket') as ToyTransport,
    unserved: !!adapter?.traits?.unserved_transports?.includes('mqtt'),
    patch: (transport: ToyTransport) => ({ protocol_config: { ...value, transport } }),
  }
}
