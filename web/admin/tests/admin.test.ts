import { describe, expect, test } from 'vitest'
import { createFakeServices } from '../src/api/fake/services'
import { requestContext } from '../src/api/context'

async function signedIn(username: string) {
  const api = createFakeServices({ delay: 0 })
  await api.auth.login(username, 'x')
  const tenants = await api.tenants.list()
  requestContext.tenantId = tenants[0]!.id
  return api
}

describe('the demo of the administration pages', () => {
  test('keeps conversations from an account until it is granted', async () => {
    const api = await signedIn('admin')
    await expect(api.admin.conversations({ device_id: 'toy-1' }, {})).rejects.toMatchObject({ code: 'admin.permission_denied' })
    const me = (await api.admin.accounts({})).items.find((a) => a.username === 'admin')!
    await api.admin.updateAccount(me.id, { grants: ['conversation.read'] })
    const found = await api.admin.conversations({ device_id: 'toy-1' }, {})
    expect(found.items.length).toBeGreaterThan(0)
    await api.admin.messages(found.items[0]!.id, {})
    const actions = (await api.admin.auditLogs({})).items.map((e) => e.action)
    expect(actions.slice(0, 2)).toEqual(['conversation.read', 'account.grant'])
  })

  test('finds a person by the whole value only, and shows it masked', async () => {
    const api = await signedIn('admin')
    expect(await api.admin.lookupAppUser({ phone: '+999' })).toBeNull()
    const found = await api.admin.lookupAppUser({ phone: '+99900000001' })
    expect(found?.id).toBe('user-0001')
    expect(found?.phone).not.toContain('+999')
    expect(found).not.toHaveProperty('full_phone')
  })

  test('never gives a secret back', async () => {
    const api = await signedIn('admin')
    const made = await api.admin.createCredential({ kind: 'llm', provider: 'anthropic', name: 'second', secret: 'demo-value' })
    expect(made.secret_set).toBe(true)
    expect(JSON.stringify(await api.admin.credentials({}))).not.toContain('demo-value')
  })

  test('applies the category defaults once', async () => {
    const api = await signedIn('admin')
    const product = await api.products.create({ name: 'Bare', category: 'ai_toy', protocol: 'xiaozhi', capabilities: ['voice', 'mcp'], provisioning: 'activation_code', thing_model: { properties: [], events: [], services: [] }, presentation: {}, new_category: null })
    expect((await api.products.applyDefaults(product.id)).properties).toEqual(['volume', 'brightness', 'battery'])
    expect((await api.products.applyDefaults(product.id)).properties).toEqual([])
  })
})
