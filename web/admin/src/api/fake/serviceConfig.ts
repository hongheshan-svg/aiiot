// The demo's idea of what a server with demo providers says about services.
import type { Credential, ServiceCatalog, ServiceField, ServiceKind, ServiceOverview, ServiceState, ServiceTest, ServiceTestResult, SystemStatus } from '../admin'
import { ApiError } from '../services'

const kinds: ServiceKind[] = ['asr', 'llm', 'tts', 'vision', 'speaker', 'sms', 'email', 'push']

const name = (zh: string, en: string) => ({ 'zh-CN': zh, 'en-US': en })
const key: ServiceField = { id: 'secret', type: 'string', secret: true, required: false, name: name('密钥', 'Key') }
const address = (id: string, type: 'url' | 'host'): ServiceField => ({ id, type, secret: false, required: true, name: name('服务地址', 'Address') })
const provider = (id: string, title: string, fields: ServiceField[]) =>
  ({ name: id, title: name(title, title), purpose: name('演示用', 'For the demo'), testable: true, fields: [...fields, key] })

export const catalog: ServiceCatalog = {
  kinds: kinds.map((kind) => ({
    kind,
    providers: kind === 'asr' || kind === 'tts' ? [provider('demo_speech', 'Demo speech', [])]
      : kind === 'llm' || kind === 'vision'
        ? [provider('demo_model', 'Demo model', [address('base_url', 'url'), { id: 'model', type: 'string', secret: false, required: true, name: name('模型', 'Model') }])]
        : kind === 'email' ? [provider('demo_mail', 'Demo mail', [address('host', 'host')])] : [],
  })),
}

const needs: [ServiceOverview['features'][number]['feature'], ServiceKind[]][] = [
  ['conversation', ['asr', 'llm', 'tts']], ['vision', ['vision']], ['voiceprint', ['speaker']], ['sms_sign_in', ['sms']], ['email', ['email']], ['push', ['push']],
]

export function overview(own: Credential[], platform: Credential[], allowed: boolean, forPlatform: boolean): ServiceOverview {
  const applies = (kind: ServiceKind): { source: ServiceState['source']; rows: Credential[] } => {
    const mine = (forPlatform ? platform : own).filter((c) => c.kind === kind)
    if (mine.length) return { source: forPlatform ? 'platform' : 'tenant', rows: mine.filter((c) => c.enabled) }
    const theirs = !forPlatform && allowed ? platform.filter((c) => c.kind === kind && c.enabled) : []
    return { source: theirs.length ? 'platform' : 'none', rows: theirs }
  }
  const states = kinds.map((kind): ServiceState => {
    let set = applies(kind)
    if (kind === 'vision' && set.source === 'none') set = applies('llm')
    const row = set.rows.find((c) => c.is_default) ?? set.rows[0]
    const providers = catalog.kinds.find((k) => k.kind === kind)!.providers.length > 0
    if (!row) return { kind, providers, source: set.source, state: set.source === 'none' ? 'not_configured' : 'disabled' }
    const hidden = set.source === 'platform' && !forPlatform
    return {
      kind, providers, source: set.source, state: row.status.state, ok_since: row.status.ok_since,
      ...(hidden ? {} : { provider: row.provider, reason: row.status.reason, tested_at: row.status.tested_at }),
    }
  })
  const broken = (kind: ServiceKind) => ['not_configured', 'disabled', 'failing'].includes(states.find((s) => s.kind === kind)!.state)
  return {
    platform_allowed: forPlatform || allowed, kinds: states,
    features: needs.map(([feature, list]) => {
      const missing = list.filter(broken)
      return { feature, ready: !missing.length, missing }
    }),
  }
}

/** A key that contains "wrong" is refused, so that the demo can show a failure. */
export function test(rows: Credential[], input: ServiceTest): ServiceTestResult {
  const row = input.credential_id ? rows.find((c) => c.id === input.credential_id) : undefined
  if (input.credential_id && !row) throw new ApiError(404, 'credential.not_found')
  const kind = row?.kind ?? input.kind!
  const failed = !!input.secret?.includes('wrong')
  const saved = !!row && !input.config && input.secret === undefined
  const tested_at = new Date().toISOString()
  if (saved) {
    row.status = failed ? { state: 'failing', reason: 'wrong_key', tested_at } : { state: 'ok', tested_at, ok_since: row.status.ok_since ?? tested_at }
  }
  return {
    ok: !failed, reason: failed ? 'wrong_key' : undefined, duration_ms: 240, saved, tested_at,
    text: !failed && (kind === 'llm' || kind === 'vision') ? 'OK' : undefined,
  }
}

export const system: SystemStatus = {
  components: [['store', 'sqlite'], ['bus', 'nats'], ['kv', 'memory'], ['blob', 'local'], ['tsdb', 'sqlite']]
    .map(([component, driver]) => ({ component: component!, driver: driver!, healthy: true })),
}
