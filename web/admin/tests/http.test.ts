import { describe, expect, test } from 'vitest'
import { requestContext } from '@/api/context'
import { HttpClient, REFRESH_KEY, type TokenStore } from '@/api/http/client'
import { errorCodes } from '@/api/http/contract'
import { createHttpServices } from '@/api/http'
import { ApiError } from '@/api/services'
import { i18n } from '@/i18n'

interface Call {
  method: string
  url: string
  headers: Record<string, string>
  body: unknown
}

type Answer = { status?: number; body?: unknown } | 'network'

/** A server made of one function, and the record of what it was asked. */
function server(answer: (call: Call) => Answer) {
  const calls: Call[] = []
  const fetch = async (url: unknown, init?: RequestInit) => {
    const call: Call = {
      method: init?.method ?? 'GET',
      url: String(url).replace('/api/admin/v1', ''),
      headers: (init?.headers ?? {}) as Record<string, string>,
      body: init?.body ? JSON.parse(String(init.body)) : undefined,
    }
    calls.push(call)
    const out = answer(call)
    if (out === 'network') throw new TypeError('failed to fetch')
    const status = out.status ?? 200
    return new Response(out.body === undefined ? null : JSON.stringify(out.body), { status: out.body === undefined && status === 200 ? 204 : status })
  }
  return { calls, fetch: fetch as typeof globalThis.fetch, to: (path: string) => calls.filter((c) => c.url.startsWith(path)) }
}

function memory(): TokenStore {
  const items = new Map<string, string>()
  return { getItem: (k) => items.get(k) ?? null, setItem: (k, v) => void items.set(k, v), removeItem: (k) => void items.delete(k) }
}

const account = { id: 'a1', username: 'someone', role: 'platform_admin', status: 'active', created_at: '2027-01-01T00:00:00Z' }
const pair = (n: number) => ({ access_token: `access-${n}`, refresh_token: `refresh-${n}`, expires_in: 900, account })
const problem = (status: number, code: string, errors?: unknown[]) => ({ status, body: { type: 'about:blank', title: code, status, code, errors } })

/** Signs in and counts refreshes; anything else is up to the test. */
function signedIn(answer: (call: Call) => Answer | undefined) {
  let issued = 1
  const made = server((call) => {
    if (call.url === '/auth/login') return { body: pair(1) }
    return answer(call) ?? (call.url === '/auth/refresh' ? { body: pair(++issued) } : { body: {} })
  })
  const storage = memory()
  let now = 0
  const client = new HttpClient({ fetch: made.fetch, storage, now: () => now })
  return { ...made, client, storage, pass: (seconds: number) => (now += seconds * 1000), login: () => client.login('someone', 'placeholder') }
}

describe('tokens', () => {
  test('the access token stays in memory, the refresh token in the session store', async () => {
    const s = signedIn(() => undefined)
    await s.login()
    expect(s.storage.getItem(REFRESH_KEY)).toBe('refresh-1')
    await s.client.request('GET /me', {})
    expect(s.calls.at(-1)!.headers.Authorization).toBe('Bearer access-1')
    expect(s.to('/auth/refresh')).toHaveLength(0)
  })

  test('a token about to expire is rotated first, once for all who wait', async () => {
    const s = signedIn(() => undefined)
    await s.login()
    s.pass(880)
    await Promise.all([s.client.request('GET /me', {}), s.client.request('GET /context', {}), s.client.request('GET /catalog', {})])
    expect(s.to('/auth/refresh')).toHaveLength(1)
    expect(s.to('/auth/refresh')[0]!.body).toEqual({ refresh_token: 'refresh-1' })
    expect(s.to('/context')[0]!.headers.Authorization).toBe('Bearer access-2')
    expect(s.storage.getItem(REFRESH_KEY)).toBe('refresh-2')
  })

  test('a request refused as expired is repeated with a new token', async () => {
    const s = signedIn((c) => (c.url === '/me' && c.headers.Authorization === 'Bearer access-1' ? problem(401, 'auth.token_expired') : undefined))
    await s.login()
    await s.client.request('GET /me', {})
    expect(s.to('/me').map((c) => c.headers.Authorization)).toEqual(['Bearer access-1', 'Bearer access-2'])
  })

  test('a refused refresh ends the session and says so', async () => {
    const s = signedIn((c) => (c.url === '/auth/refresh' ? problem(401, 'auth.refresh_token_invalid') : problem(401, 'auth.token_expired')))
    let told = 0
    s.client.onExpired(() => told++)
    await s.login()
    await expect(s.client.request('GET /me', {})).rejects.toMatchObject({ code: 'auth.refresh_token_invalid' })
    expect(told).toBe(1)
    expect(s.client.signedIn).toBe(false)
  })

  test('a server that cannot be reached does not end the session', async () => {
    const s = signedIn((c) => (c.url === '/auth/refresh' ? 'network' : undefined))
    await s.login()
    s.pass(900)
    await expect(s.client.request('GET /me', {})).rejects.toMatchObject({ status: 0, code: 'console.network' })
    expect(s.client.signedIn).toBe(true)
  })

  test('a command is never sent a second time', async () => {
    const s = signedIn((c) => (c.url.endsWith('/properties') ? problem(401, 'auth.token_expired') : undefined))
    await s.login()
    const write = () => s.client.request('POST /devices/{device_id}/properties', { path: { device_id: 'd1' }, body: { values: { relay: true } }, once: true })
    await expect(write()).rejects.toMatchObject({ code: 'auth.token_expired' })
    expect(s.to('/devices/d1/properties')).toHaveLength(1)
    // The next command finds a fresh token and a key of its own.
    await expect(write()).rejects.toBeInstanceOf(ApiError)
    const [first, second] = s.to('/devices/d1/properties')
    expect(second!.headers.Authorization).toBe('Bearer access-2')
    expect(first!.headers['Idempotency-Key']).toMatch(/^[0-9a-f]{32}$/)
    expect(second!.headers['Idempotency-Key']).not.toBe(first!.headers['Idempotency-Key'])
  })

  test('sign-out forgets the tokens and tells the server', async () => {
    const s = signedIn(() => undefined)
    await s.login()
    await s.client.logout()
    expect(s.client.signedIn).toBe(false)
    expect(s.to('/auth/logout')[0]!.body).toEqual({ refresh_token: 'refresh-1' })
  })
})

describe('tenant and language headers', () => {
  test('a platform administrator names the tenant, except for the tenant list', async () => {
    const s = signedIn((c) => (c.url.startsWith('/tenants') ? { body: { items: [], next_cursor: '' } } : undefined))
    await s.login()
    requestContext.tenantId = 't-9'
    requestContext.locale = 'en'
    await s.client.request('GET /products', {})
    await s.client.request('GET /tenants', {})
    expect(s.to('/products')[0]!.headers).toMatchObject({ 'X-Tenant-Id': 't-9', 'Accept-Language': 'en' })
    expect(s.to('/tenants')[0]!.headers['X-Tenant-Id']).toBeUndefined()
  })
})

describe('errors', () => {
  test('a problem document becomes a code and its fields', async () => {
    const s = signedIn((c) =>
      c.url === '/devices' ? problem(422, 'request.validation_failed', [{ field: 'device_key', code: 'required', detail: 'needed' }]) : undefined,
    )
    await s.login()
    await expect(s.client.request('POST /devices', { body: { product_id: 'p', device_key: '' } })).rejects.toMatchObject({
      status: 422,
      code: 'request.validation_failed',
      fields: [{ field: 'device_key', code: 'required', detail: 'needed' }],
    })
  })

  test('an answer that is no problem document is still an error with a code', async () => {
    const client = new HttpClient({ storage: memory(), fetch: (async () => new Response('<html>bad gateway</html>', { status: 502 })) as typeof fetch })
    await expect(client.login('a', 'b')).rejects.toMatchObject({ status: 502, code: 'server.unavailable' })
  })

  test('every code of the contract has a message in every language', () => {
    for (const locale of ['zh-CN', 'en'] as const) {
      const missing = errorCodes.filter((code) => !i18n.global.te(`errors.${code}`, locale))
      expect(missing, locale).toEqual([])
    }
  })
})

describe('cursors', () => {
  const pages: Record<string, { items: number[]; next_cursor: string }> = {
    '': { items: [1, 2], next_cursor: 'b' },
    b: { items: [3], next_cursor: 'c' },
    c: { items: [4], next_cursor: '' },
  }
  const paged = () =>
    signedIn((c) =>
      c.url.startsWith('/products') ? { body: pages[new URL(c.url, 'http://x').searchParams.get('cursor') ?? ''] } : undefined,
    )

  test('a list is followed to its end', async () => {
    const s = paged()
    await s.login()
    expect(await s.client.all('GET /products', {})).toEqual([1, 2, 3, 4])
    expect(s.to('/products').map((c) => c.url)).toEqual(['/products?limit=100', '/products?limit=100&cursor=b', '/products?limit=100&cursor=c'])
  })

  test('and no further than asked', async () => {
    const s = paged()
    await s.login()
    expect(await s.client.all('GET /products', {}, 2)).toEqual([1, 2])
    expect(s.to('/products')).toHaveLength(1)
  })

  test('a device page passes the cursor and the total through', async () => {
    const made = server((c) => (c.url === '/auth/login' ? { body: pair(1) } : { body: { items: [], next_cursor: 'n2', total: 41 } }))
    const api = createHttpServices({ fetch: made.fetch, storage: memory() })
    await api.auth.login('someone', 'placeholder')
    const page = await api.devices.list({ categories: ['a', 'b'], include_sub_devices: false, limit: 20, cursor: 'n1' })
    expect(page).toEqual({ items: [], next_cursor: 'n2', total: 41 })
    expect(made.calls.at(-1)!.url).toBe('/devices?category=a%2Cb&behind_gateway=false&limit=20&cursor=n1')
  })
})
