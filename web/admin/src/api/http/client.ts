// Talks to the admin API: tokens, the tenant header, problem documents and
// cursors. Which operations exist and what they take comes from the generated
// contract.
//
// Where the tokens are: the access token (15 minutes) only in memory; the
// refresh token in sessionStorage, so that a reload keeps the sign-in and
// closing the tab ends it. The API takes tokens in headers and bodies, so no
// cookie the scripts cannot read is possible.
import { requestContext } from '../context'
import { ApiError, type FieldProblem } from '../services'
import type { Operations, Schemas } from './contract'

export const REFRESH_KEY = 'aiiot.admin.refresh'
/** A token that is about to expire is replaced before it is used. */
const EARLY_MS = 30_000
const PAGE = 100

export interface TokenStore {
  getItem(key: string): string | null
  setItem(key: string, value: string): void
  removeItem(key: string): void
}

export interface Posted {
  /** `POST` when absent. */
  method?: string
  url: string
  headers: Record<string, string>
  form: FormData
  onProgress?: (share: number) => void
  signal?: AbortSignal
}

/** Sends a form and tells how far it is; `fetch` cannot tell that. */
export function postForm({ method = 'POST', url, headers, form, onProgress, signal }: Posted): Promise<{ status: number; text: string }> {
  return new Promise((resolve, reject) => {
    const cancelled = () => new ApiError(0, 'console.cancelled')
    if (signal?.aborted) return reject(cancelled())
    const xhr = new XMLHttpRequest()
    const abort = () => xhr.abort()
    xhr.open(method, url)
    for (const [name, value] of Object.entries(headers)) xhr.setRequestHeader(name, value)
    xhr.upload.onprogress = (e) => e.lengthComputable && onProgress?.(e.loaded / e.total)
    xhr.onload = () => resolve({ status: xhr.status, text: xhr.responseText })
    xhr.onerror = () => reject(new ApiError(0, 'console.network'))
    xhr.onabort = () => reject(cancelled())
    xhr.onloadend = () => signal?.removeEventListener('abort', abort)
    signal?.addEventListener('abort', abort)
    xhr.send(form)
  })
}

export interface ClientOptions {
  base?: string
  fetch?: typeof fetch
  storage?: TokenStore
  now?: () => number
  postForm?: typeof postForm
}

type Operation = keyof Operations
type Part<K extends Operation, P extends keyof Operations[K]> = [Operations[K][P]] extends [never] ? object : Record<P, Operations[K][P]>
export type Request<K extends Operation> = {
  path?: Record<string, string>
  query?: Operations[K]['query'] extends never ? never : Partial<Operations[K]['query']>
  /** Sent with `Idempotency-Key`; a new one for each call of the client. */
  idempotent?: boolean
  /** A command for a device: sent once, whatever happens. */
  once?: boolean
  /** The `Idempotency-Key` of one confirmed action, kept across its retries. */
  key?: string
  /** A platform administrator's own matters: no tenant is named. */
  noTenant?: boolean
} & Part<K, 'body'>

interface Sent {
  method: string
  url: string
  body?: string
  headers: Record<string, string>
}

/** `crypto.randomUUID` needs a secure context; a console on a LAN may have none. */
export function idempotencyKey(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) => b.toString(16).padStart(2, '0')).join('')
}

export class HttpClient {
  private readonly base: string
  private readonly send: typeof fetch
  private readonly sendForm: typeof postForm
  private readonly storage: TokenStore
  private readonly now: () => number
  private access = ''
  private expiresAt = 0
  private refreshing: Promise<Schemas['TokenPair']> | null = null
  private expired: () => void = () => {}
  /** Platform administrators name the tenant they act in. */
  namesTenant = false

  constructor(options: ClientOptions = {}) {
    this.base = options.base ?? '/api/admin/v1'
    this.send = options.fetch ?? ((input, init) => fetch(input, init))
    this.sendForm = options.postForm ?? postForm
    this.storage = options.storage ?? sessionStorage
    this.now = options.now ?? Date.now
  }

  onExpired(listener: () => void): void {
    this.expired = listener
  }

  get signedIn(): boolean {
    return !!this.storage.getItem(REFRESH_KEY)
  }

  private keep(pair: Schemas['TokenPair']): Schemas['TokenPair'] {
    this.access = pair.access_token
    this.expiresAt = this.now() + pair.expires_in * 1000
    this.storage.setItem(REFRESH_KEY, pair.refresh_token)
    this.namesTenant = pair.account.role === 'platform_admin'
    return pair
  }

  private forget(): void {
    this.access = ''
    this.expiresAt = 0
    this.storage.removeItem(REFRESH_KEY)
    this.namesTenant = false
  }

  private end(): void {
    const was = this.signedIn
    this.forget()
    if (was) this.expired()
  }

  async login(username: string, password: string): Promise<Schemas['TokenPair']> {
    this.forget()
    const sent = this.build('POST', '/auth/login', {}, { username, password })
    return this.keep((await this.perform(sent)) as Schemas['TokenPair'])
  }

  async logout(): Promise<void> {
    const token = this.storage.getItem(REFRESH_KEY)
    this.forget()
    if (!token) return
    await this.perform(this.build('POST', '/auth/logout', {}, { refresh_token: token }))
  }

  /** One rotation at a time: every waiting request gets its result. */
  refresh(): Promise<Schemas['TokenPair']> {
    this.refreshing ??= this.rotate().finally(() => (this.refreshing = null))
    return this.refreshing
  }

  private async rotate(): Promise<Schemas['TokenPair']> {
    const token = this.storage.getItem(REFRESH_KEY)
    if (!token) throw new ApiError(401, 'auth.refresh_token_invalid')
    try {
      const pair = (await this.perform(this.build('POST', '/auth/refresh', {}, { refresh_token: token }))) as Schemas['TokenPair']
      // Signed out while waiting: the answer is of no use.
      if (this.storage.getItem(REFRESH_KEY) !== token) throw new ApiError(401, 'auth.refresh_token_invalid')
      return this.keep(pair)
    } catch (e) {
      // A server that cannot be reached says nothing about the token.
      if (e instanceof ApiError && (e.status === 401 || e.status === 403)) this.end()
      throw e
    }
  }

  async request<K extends Operation>(operation: K, options: Request<K>): Promise<Operations[K]['response']> {
    const [method, template] = operation.split(' ') as [string, string]
    const { path = {}, query, body, idempotent, once, key, noTenant } = options as Request<K> & { body?: unknown; query?: object }
    const url = template.replace(/\{(\w+)\}/g, (_, name: string) => encodeURIComponent(path[name] ?? ''))
    const sent = this.build(method, url, (query ?? {}) as Record<string, unknown>, body)
    if (idempotent || once || key) sent.headers['Idempotency-Key'] = key ?? idempotencyKey()

    if (!this.access || this.now() >= this.expiresAt - EARLY_MS) await this.refresh()
    const used = this.access
    try {
      return (await this.perform(this.authorised(sent, url, noTenant))) as Operations[K]['response']
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      if (e.code === 'auth.account_disabled') this.end()
      if (e.status !== 401) throw e
      // The token is not usable. Whoever asked first has rotated already.
      if (once) {
        if (this.access === used) this.expiresAt = 0
        throw e
      }
      if (this.access === used) await this.refresh()
      try {
        return (await this.perform(this.authorised(sent, url, noTenant))) as Operations[K]['response']
      } catch (again) {
        if (again instanceof ApiError && again.status === 401) this.end()
        throw again
      }
    }
  }

  /** A file with its fields, as `multipart/form-data`. */
  async upload<K extends Operation>(
    operation: K,
    form: FormData,
    { path = {}, ...control }: { onProgress?: (share: number) => void; signal?: AbortSignal; path?: Record<string, string> } = {},
  ): Promise<Operations[K]['response']> {
    const [method, template] = operation.split(' ') as [string, string]
    const url = template.replace(/\{(\w+)\}/g, (_, name: string) => encodeURIComponent(path[name] ?? ''))
    const post = async () => {
      const { headers, url: full } = this.authorised(this.build(method, url, {}), url)
      const { status, text } = await this.sendForm({ method, url: full, headers, form, ...control })
      return answer(status, text) as Operations[K]['response']
    }
    if (!this.access || this.now() >= this.expiresAt - EARLY_MS) await this.refresh()
    const used = this.access
    try {
      return await post()
    } catch (e) {
      if (!(e instanceof ApiError) || e.status !== 401) throw e
      if (this.access === used) await this.refresh()
      return post()
    }
  }

  /**
   * Server-sent events, read with `fetch` so that the token goes in a header.
   * Returns when the server closes the stream or `signal` aborts.
   */
  async stream(path: string, on: (event: string, data: unknown) => void, signal: AbortSignal): Promise<void> {
    const open = async () => {
      const sent = this.authorised(this.build('GET', path, {}), path)
      try {
        return await this.send(sent.url, { headers: { ...sent.headers, Accept: 'text/event-stream' }, signal, cache: 'no-store' })
      } catch {
        if (signal.aborted) return null
        throw new ApiError(0, 'console.network')
      }
    }
    if (!this.access || this.now() >= this.expiresAt - EARLY_MS) await this.refresh()
    const used = this.access
    let response = await open()
    if (response?.status === 401) {
      if (this.access === used) await this.refresh()
      response = await open()
    }
    if (!response) return
    if (!response.ok || !response.body) {
      answer(response.status, await response.text())
      throw new ApiError(response.status, 'server.unavailable')
    }
    const reader = response.body.getReader()
    const decoder = new TextDecoder()
    const parse = eventParser(on)
    try {
      for (;;) {
        const { done, value } = await reader.read()
        if (done) return
        parse(decoder.decode(value, { stream: true }))
      }
    } catch {
      if (!signal.aborted) throw new ApiError(0, 'console.network')
    }
  }

  /** Every item of a list, page by page, up to `max`. */
  async all<K extends Operation>(
    operation: K,
    options: Request<K>,
    max = 5000,
  ): Promise<Operations[K]['response'] extends { items: Array<infer T> } ? T[] : never> {
    const items: unknown[] = []
    let cursor: string | undefined
    do {
      const query = { ...(options.query as object), limit: PAGE, cursor }
      const page = (await this.request(operation, { ...options, query } as unknown as Request<K>)) as { items: unknown[]; next_cursor: string }
      items.push(...page.items)
      cursor = page.next_cursor || undefined
    } while (cursor && items.length < max)
    return items as never
  }

  private build(method: string, path: string, query: Record<string, unknown>, body?: unknown): Sent {
    const search = new URLSearchParams()
    for (const [name, value] of Object.entries(query)) {
      if (value !== undefined && value !== null && value !== '') search.set(name, String(value))
    }
    const headers: Record<string, string> = { 'Accept-Language': requestContext.locale }
    if (body !== undefined) headers['Content-Type'] = 'application/json'
    const tail = search.toString()
    return { method, url: `${this.base}${path}${tail ? `?${tail}` : ''}`, body: body === undefined ? undefined : JSON.stringify(body), headers }
  }

  private authorised(sent: Sent, path: string, noTenant = false): Sent {
    const headers: Record<string, string> = { ...sent.headers, Authorization: `Bearer ${this.access}` }
    // The tenant list is the platform's own.
    if (this.namesTenant && !noTenant && requestContext.tenantId && !path.startsWith('/tenants')) headers['X-Tenant-Id'] = requestContext.tenantId
    return { ...sent, headers }
  }

  private async perform({ method, url, body, headers }: Sent): Promise<unknown> {
    let response: Response
    let text: string
    try {
      response = await this.send(url, { method, body, headers })
      text = await response.text()
    } catch {
      throw new ApiError(0, 'console.network')
    }
    return answer(response.status, text)
  }
}

/** Takes the text of an event stream in any pieces; `data` is JSON. */
export function eventParser(on: (event: string, data: unknown) => void): (text: string) => void {
  let rest = ''
  return (text) => {
    const blocks = (rest + text).split('\n\n')
    rest = blocks.pop()!
    for (const block of blocks) {
      let event = ''
      const data: string[] = []
      for (const line of block.split('\n')) {
        if (line.startsWith('event: ')) event = line.slice(7)
        else if (line.startsWith('data: ')) data.push(line.slice(6))
      }
      if (event && data.length) on(event, JSON.parse(data.join('\n')))
    }
  }
}

/** What a response says: its value, or its problem as an error. */
function answer(status: number, text: string): unknown {
  let parsed: unknown
  try {
    parsed = text ? JSON.parse(text) : undefined
  } catch {
    throw new ApiError(status, 'server.unavailable')
  }
  if (status >= 200 && status < 300) return parsed
  throw problem(status, parsed)
}

export function problem(status: number, body: unknown): ApiError {
  const found = body as Partial<Schemas['Problem']> | undefined
  if (!found?.code) return new ApiError(status, status >= 500 ? 'server.unavailable' : 'unknown')
  const fields: FieldProblem[] = (found.errors ?? []).map((f) => ({ field: f.field, code: f.code, detail: f.detail }))
  return new ApiError(status, found.code, fields)
}
