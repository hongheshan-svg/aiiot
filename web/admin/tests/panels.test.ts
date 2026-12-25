import { describe, test } from 'vitest'
import { strict as assert } from 'node:assert'
import { createFakeServices } from '../src/api/fake/services'
import { requestContext } from '../src/api/context'
import { panelsFor } from '../src/registry/panels'

async function tabs(deviceId: string): Promise<string[]> {
  requestContext.tenantId = 'ten-1'
  const api = createFakeServices({ delay: 0 })
  const device = await api.devices.get(deviceId)
  const product = await api.products.get(device.product_id)
  return panelsFor({ device, product }).map((p) => p.id)
}

describe('the device page follows the product capabilities', () => {
  test('AI toy', async () => {
    assert.deepEqual(await tabs('toy-1'), ['overview', 'conversations', 'control', 'upgrade', 'debug', 'config'])
  })
  test('industrial gateway', async () => {
    assert.deepEqual(await tabs('gw-1'), ['overview', 'data', 'subdevices', 'control', 'upgrade', 'debug', 'config'])
  })
  test('learning camera', async () => {
    assert.deepEqual(await tabs('learn-1'), ['overview', 'conversations', 'collection', 'control', 'upgrade', 'debug', 'config'])
  })
  test('meter behind a gateway: no connection of its own', async () => {
    assert.deepEqual(await tabs('gw-1-m1'), ['overview', 'data', 'control', 'config'])
  })
  test('read-only sensor: nothing to control', async () => {
    assert.deepEqual(await tabs('gw-1-m5'), ['overview', 'data', 'config'])
  })
})
