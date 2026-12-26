import { describe, expect, test } from 'vitest'
import { requestContext } from '@/api/context'
import { createFakeServices } from '@/api/fake/services'
import { groupBy, silentShare } from '@/derive/wake'
import { crc32, zip } from '@/lib/zip'
import { collect } from '@/views/wake/export'

async function demo(username: string) {
  const api = createFakeServices({ delay: 0 })
  await api.auth.login(username, 'x')
  requestContext.tenantId = 'ten-1'
  return api
}

describe('wake counts', () => {
  test('the share goes by the wake-ups whose outcome is known', () => {
    const counts = { wakes: 10, followed_by_speech: 6, followed_by_nothing: 2, second_check_accepted: 0, second_check_rejected: 0, second_check_failed: 0 }
    expect(silentShare(counts)).toEqual({ share: 0.25, of: 8 })
    expect(silentShare({ ...counts, followed_by_speech: 0, followed_by_nothing: 0 })).toBeNull()
  })
  test('grouping adds up', async () => {
    const api = await demo('admin')
    const stats = await api.wake.statistics('toy', {})
    for (const by of ['day', 'model_version', 'sensitivity'] as const) {
      expect(groupBy(stats.items, by).reduce((n, g) => n + g.wakes, 0)).toBe(stats.totals.wakes)
    }
  })
})

test('an archive holds its files with their checksums', () => {
  expect(crc32(new TextEncoder().encode('123456789'))).toBe(0xcbf43926)
  const bytes = new Uint8Array(zip([{ name: 'a', data: new Uint8Array([1, 2]) }]).flatMap((p) => [...p]))
  const view = new DataView(bytes.buffer)
  expect(view.getUint32(0, true)).toBe(0x04034b50)
  expect(view.getUint32(bytes.length - 22, true)).toBe(0x06054b50)
  expect(view.getUint16(bytes.length - 12, true)).toBe(1)
})

test('recordings are exported only with the grant, which no role holds', async () => {
  const api = await demo('admin')
  await expect(api.wake.samples('toy')).rejects.toMatchObject({ code: 'admin.permission_denied' })
  const me = (await api.admin.accounts({})).items.find((a) => a.username === 'admin')!
  await api.admin.updateAccount(me.id, { grants: ['wake_recording.export'] })
  const list = await api.wake.samples('toy')
  const archives: number[] = []
  const made = await collect(list.items.slice(0, 3), (id) => api.wake.sample(id), {
    stopped: () => false, progress: () => {}, archive: (parts) => archives.push(parts.length),
  })
  expect(made).toBe(3)
  expect(archives).toHaveLength(1)
})

test('a model is released only with its file and not withdrawn while in use', async () => {
  const api = await demo('admin')
  await api.wake.words('toy')
  await expect(api.wake.updateModel('wm-4', { state: 'released' })).rejects.toMatchObject({ code: 'wake_model.no_file' })
  await expect(api.wake.updateModel('wm-3', { state: 'withdrawn' })).rejects.toMatchObject({ code: 'wake_model.in_use' })
})
