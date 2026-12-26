// The administration pages of the demo, in memory and loaded on first use.
// Every person, number, address and conversation here is invented.
import type {
  Account, AdminService, AgentTemplate, AppUser, AuditEntry, BrandSettings, Conversation, Credential, Cursored, VoiceSlots,
  NewAccount, PresetVoice, TemplateInput, TenantRecord, Transcript,
} from '../admin'
import { catalog, overview, system, test as testService } from './serviceConfig'
import { requestContext } from '../context'
import { ApiError } from '../services'
import type { Agent, Id, Page } from '../types'
import { permissionsOf } from './access'
import { ago, empty, type TenantData } from './seed'
import { tx } from './text'

export interface FakeAdminHost {
  tenants: TenantData[]
  accounts: Account[]
  /** Who is signed in. */
  me(): Account
  read<T>(key: string, run: () => T): Promise<T>
  write<T>(key: string, run: () => T): Promise<T>
}

interface Person extends AppUser {
  full_phone: string
  full_email: string
}

interface Extra {
  people: Person[]
  audit: AuditEntry[]
  brands: BrandSettings[]
  credentials: Credential[]
  conversations: Conversation[]
  messages: Map<string, Transcript[]>
}

/** What the demo's people and devices said to each other; only the toys tenant has any. */
function seedTalk(data: TenantData): Pick<Extra, 'conversations' | 'messages'> {
  if (!data.devices.some((d) => d.id === 'toy-1')) return { conversations: [], messages: new Map() }
  const talk = (id: Id, device_id: Id, user_id: Id, agent_id: Id, agent_name: string, minutes: number, turn_count: number): Conversation => ({
    id, device_id, device_name: data.devices.find((d) => d.id === device_id)!.name, device_key: device_id, user_id, agent_id, agent_name,
    started_at: ago(minutes), ended_at: ago(minutes - 2), turn_count,
  })
  const conversations = [
    talk('s-1', 'toy-1', 'user-0001', 'ag-bear', tx('故事熊', 'Story Bear'), 12, 3),
    talk('s-3', 'learn-1', 'user-0002', 'ag-teacher', tx('自然老师', 'Nature Teacher'), 30, 2),
    talk('s-2', 'toy-1', 'user-0001', 'ag-bear', tx('故事熊', 'Story Bear'), 60 * 20, 2),
  ]
  const messages = new Map<Id, Transcript[]>()
  const msg = (id: string, role: Transcript['role'], text: string, minutes: number, tool_name = ''): Transcript => ({ id, role, text, emotion: '', tool_name, created_at: ago(minutes) })
  messages.set('s-1', [
    msg('m1', 'user', tx('月亮为什么一直跟着我？', 'Why does the moon keep following me?'), 12),
    msg('m2', 'assistant', tx('因为月亮离我们特别特别远。你走几步，看它的方向几乎没变，就像它在跟着你。', 'Because the moon is very, very far away. A few steps hardly change where you see it, so it seems to come along.'), 12),
    msg('m3', 'user', tx('那我要听恐龙的故事。', 'Now I want a dinosaur story.'), 11),
    msg('m4', 'assistant', tx('好呀！从前有一只很怕打喷嚏的小三角龙……', 'Sure! There was once a little triceratops who was afraid of sneezing…'), 11),
    msg('m5', 'user', tx('小声一点。', 'Quieter, please.'), 10),
    msg('m6', 'tool', 'volume: 40', 10, 'self.audio_speaker.set_volume'),
    msg('m7', 'assistant', tx('好，我们小声讲。', 'Okay, in a small voice.'), 10),
  ])
  messages.set('s-2', [
    msg('m8', 'user', tx('晚安。', 'Good night.'), 1200),
    msg('m9', 'assistant', tx('晚安，做个好梦。', 'Good night, sweet dreams.'), 1200),
  ])
  messages.set('s-3', [
    msg('m10', 'tool', tx('照片：银杏叶', 'Photo: ginkgo leaf'), 30, 'capture'),
    msg('m11', 'assistant', tx('这是一片银杏叶，像一把小扇子。', 'This is a ginkgo leaf, shaped like a little fan.'), 30),
    msg('m12', 'user', tx('它为什么是黄色的？', 'Why is it yellow?'), 29),
    msg('m13', 'assistant', tx('秋天叶子里的绿色先退掉了，藏着的黄色就露出来了。', 'In autumn the green fades first, and the yellow that was hiding shows through.'), 29),
  ])
  return { conversations, messages }
}

const refuse = (status: number, code: string, field?: string, problem = 'not_allowed') =>
  new ApiError(status, code, field ? [{ field, code: problem }] : [])
const invalid = (field: string, code = 'invalid_format') => new ApiError(422, 'request.validation_failed', [{ field, code }])

function page<T>(items: T[], { cursor, limit }: Cursored): Page<T> {
  const start = Number(cursor || 0)
  const end = start + (limit ?? 20)
  return { items: items.slice(start, end), next_cursor: end < items.length ? String(end) : '' }
}

export function createFakeAdmin(host: FakeAdminHost): AdminService {
  const extras = new Map<string, Extra>()
  const tenantStates = new Map<string, TenantRecord>()
  let nextId = 1
  const newId = (prefix: string) => `${prefix}-demo-${nextId++}`

  function data(): TenantData {
    const found = host.tenants.find((t) => t.tenant.id === requestContext.tenantId)
    if (!found) throw new ApiError(404, 'tenant.not_found')
    return found
  }

  function seedExtra(t: TenantData): Extra {
    const toys = t.devices.filter((d) => d.owner_label)
    const people: Person[] = toys.length
      ? Array.from({ length: 34 }, (_, i) => {
          const n = String(i + 1).padStart(4, '0')
          const disabled = i === 2
          return {
            id: `user-${n}`,
            nickname: tx(`演示家长 ${n}`, `Demo parent ${n}`),
            full_phone: `+9990000${n}`,
            full_email: `parent${n}@example.invalid`,
            phone: `*******${n}`,
            email: i % 3 === 0 ? null : 'p***@example.invalid',
            status: disabled ? 'disabled' : 'active',
            locale: i % 4 ? 'zh-CN' : 'en-US',
            country: i % 4 ? 'CN' : 'US',
            device_count: i === 0 ? 2 : i < 3 ? 1 : 0,
            disabled_at: disabled ? ago(60 * 24) : null,
            last_login_at: i % 5 === 4 ? null : ago(30 + i * 300),
            created_at: ago(60 * 24 * (80 - i)),
          }
        })
      : []
    const audit: AuditEntry[] = []
    const actions: [string, string, AuditEntry['actor_type'], AuditEntry['outcome'], Record<string, unknown>][] = [
      ['auth.login', 'account', 'admin', 'success', {}],
      ['auth.login', 'account', 'admin', 'failure', { reason: 'invalid_credentials' }],
      ['product.update', 'product', 'admin', 'success', { fields: ['thing_model'] }],
      ['device.command', 'device', 'admin', 'success', { service: 'sync_time' }],
      ['device.bind', 'device', 'user', 'success', {}],
      ['device.reset', 'device', 'system', 'success', {}],
    ]
    for (let i = 0; t.devices.length && i < 57; i++) {
      const [action, target, actor, outcome, detail] = actions[i % actions.length]!
      audit.push({
        id: `audit-${t.tenant.id}-${i}`, created_at: ago(7 + i * 95), actor_type: actor,
        actor_id: actor === 'admin' ? 'u-admin' : actor === 'user' ? 'user-0001' : '',
        actor_name: actor === 'admin' ? 'admin' : '', action, target_type: target,
        target_id: target === 'device' ? t.devices[i % t.devices.length]!.id : target === 'product' ? (t.products[0]?.id ?? '') : 'u-admin',
        outcome, ip: actor === 'system' ? '' : '198.51.100.7', detail,
      })
    }
    const brands: BrandSettings[] = [{
      id: `brand-${t.tenant.id}`, app_key: t.tenant.slug, logo_url: '', custom_domain: null, name: t.brand.name,
      primary_color: t.brand.primary_color, secondary_color: t.brand.secondary_color, dark_mode: 'system',
      activation_message: tx('请在 App 里输入激活码', 'Enter the activation code in the app'),
      support_url: 'https://support.example.invalid', privacy_url: 'https://legal.example.invalid/privacy',
      terms_url: 'https://legal.example.invalid/terms', terms_version: '2027-01', features: ['custom_agents'], login_methods: ['sms', 'email'],
      default_locale: 'zh-CN', supported_locales: ['zh-CN', 'en-US'],
      localized: { 'en-US': { activation_message: 'Enter the activation code in the app' } },
      phone_calling_codes: ['+86'], regions: [], voice_clone_limit: 3, updated_at: ago(60 * 24 * 5),
    }]
    const credential = (kind: Credential['kind'], provider: string, name: string, fields: string[]): Credential => ({
      id: newId('cred'), kind, provider, name, enabled: true, is_default: true, languages: [], secret_set: true,
      config_fields: fields, created_at: ago(60 * 24 * 40), updated_at: ago(60 * 24 * 3),
      status: { state: 'ok', tested_at: ago(60 * 24 * 2), ok_since: ago(60 * 24 * 30) },
    })
    const credentials = t.agents.length
      ? [credential('asr', 'demo_speech', 'demo-asr', []), credential('llm', 'demo_model', 'demo-llm', ['base_url', 'model']), credential('tts', 'demo_speech', 'demo-tts', [])]
      : []
    return { people, audit, brands, credentials, ...seedTalk(t) }
  }

  function extra(): Extra {
    const t = data()
    let found = extras.get(t.tenant.id)
    if (!found) extras.set(t.tenant.id, (found = seedExtra(t)))
    return found
  }

  function record(action: string, target_type: string, target_id: string, detail: Record<string, unknown> = {}): void {
    if (!requestContext.tenantId) return
    extra().audit.unshift({
      id: newId('audit'), created_at: ago(0), actor_type: 'admin', actor_id: host.me().id, actor_name: host.me().username,
      action, target_type, target_id, outcome: 'success', ip: '198.51.100.7', detail,
    })
  }

  /** The platform's default services, which only platform administrators see. */
  const platformCredentials: Credential[] = []
  const rowsOf = (platform?: boolean): Credential[] => {
    if (platform) need('platform_service.manage')
    return platform ? platformCredentials : extra().credentials
  }

  // The demo synthesiser stands for a vendor that sells speaker slots.
  const slotLists = new Map<string, string[]>()
  const slotsOf = (id: string, platform?: boolean): VoiceSlots => {
    const row = rowsOf(platform).find((c) => c.id === id)
    if (!row) throw new ApiError(404, 'credential.not_found')
    const ids = slotLists.get(id) ?? []
    return { supported: row.kind === 'tts', speaker_ids: [...ids], total: ids.length, used: 0, free: ids.length, spent: 0, retired: 0 }
  }
  const need = (code: string) => {
    if (!host.me().permissions.includes(code)) throw new ApiError(403, 'admin.permission_denied')
  }

  const view = (p: Person): AppUser => {
    const user: AppUser & Partial<Person> = { ...p }
    delete user.full_phone
    delete user.full_email
    return user
  }
  const person = (id: string): Person => {
    const found = extra().people.find((p) => p.id === id)
    if (!found) throw new ApiError(404, 'app_user.not_found')
    return found
  }

  const template = (a: Agent): AgentTemplate => ({
    id: a.id, name: a.name, avatar_url: a.avatar_url, description: a.description, persona_prompt: a.persona_prompt, greeting: a.greeting,
    language: a.language, voice_id: a.voice_id || null, memory_enabled: a.memory_enabled, wake_reply: a.wake_reply ?? true, instant_reply: a.instant_reply ?? true, created_at: ago(60 * 24 * 60), updated_at: ago(60 * 24),
  })

  function saveTemplate(input: Partial<TemplateInput>, id?: string): AgentTemplate {
    const t = data()
    for (const text of [input.name, input.persona_prompt, input.greeting, input.description]) {
      if (text && /blocked|违禁/i.test(text)) throw refuse(422, 'agent.content_rejected')
    }
    if (input.avatar_url && !input.avatar_url.startsWith('https://')) throw invalid('avatar_url')
    if (input.voice_id && !t.voices.some((v) => v.id === input.voice_id)) throw refuse(422, 'agent.voice_unavailable', 'voice_id')
    let found = t.agents.find((a) => a.id === id)
    if (id && !found) throw new ApiError(404, 'agent.not_found')
    if (!found) {
      found = {
        id: newId('ag'), name: '', avatar_url: '', description: '', persona_prompt: '', greeting: '', language: '', voice_id: '',
        llm_profile_id: '', memory_enabled: true, is_template: true, default_for: [],
      }
      t.agents.push(found)
    }
    Object.assign(found, input)
    record(id ? 'agent.update' : 'agent.create', 'agent', found.id)
    return template(found)
  }

  function checkAddresses(config: Record<string, unknown> | undefined): void {
    for (const [name, value] of Object.entries(config ?? {})) {
      const lower = name.toLowerCase()
      if (lower !== 'base_url' && lower !== 'endpoint') continue
      // The demo behaves as a server that lets only platform administrators set these.
      if (host.me().role !== 'platform_admin') throw invalid(`config.${name}`, 'set_by_platform')
      if (!/^(https|wss):\/\/[^@#]+$/.test(String(value))) throw invalid(`config.${name}`)
    }
  }

  const accountById = (id: string) => {
    const found = host.accounts.find((a) => a.id === id)
    if (!found) throw new ApiError(404, 'account.not_found')
    return found
  }

  const tenantRecord = (t: TenantData): TenantRecord => {
    let found = tenantStates.get(t.tenant.id)
    if (!found) tenantStates.set(t.tenant.id, (found = { ...t.tenant, created_at: ago(60 * 24 * 200), platform_services: false }))
    return found
  }

  return {
    overview: () =>
      host.read('admin.overview', () => {
        const t = data()
        const week = Date.now() - 7 * 86_400_000
        const figures = (keep: (product: string) => boolean) => {
          const devices = t.devices.filter((d) => keep(d.product_id))
          const ids = new Set(devices.map((d) => d.id))
          const alarms = { info: 0, warning: 0, critical: 0 }
          for (const a of t.alarms) if (a.active && ids.has(a.device_id)) alarms[a.level]++
          return {
            devices: {
              total: devices.length,
              activated: devices.filter((d) => d.activated_at).length,
              online: devices.filter((d) => d.online).length,
              added_last_7_days: devices.filter((d) => d.activated_at && Date.parse(d.activated_at) > week).length,
            },
            active_alarms: alarms,
          }
        }
        const categories = [...new Set(t.products.map((p) => p.category))]
        return {
          ...figures(() => true),
          categories: categories.map((category) => {
            const mine = new Set(t.products.filter((p) => p.category === category).map((p) => p.id))
            return { category, ...figures((id) => mine.has(id)) }
          }),
          products: t.products.map((p) => ({ product_id: p.id, name: p.name, category: p.category, ...figures((id) => id === p.id) })),
        }
      }),

    auditLogs: (query) =>
      host.read('admin.audit', () => {
        need('audit.read')
        const found = extra().audit.filter(
          (e) =>
            (['actor_type', 'actor_id', 'action', 'target_type', 'target_id', 'outcome'] as const).every((k) => !query[k] || e[k] === query[k]) &&
            (!query.from || e.created_at >= query.from) &&
            (!query.to || e.created_at < query.to),
        )
        return page(found, query)
      }),

    appUsers: (query) =>
      host.read('admin.appUsers', () => {
        need('app_user.read')
        return page(extra().people.filter((p) => !query.status || p.status === query.status).map(view), query)
      }),
    lookupAppUser: (by) =>
      host.write('admin.lookup', () => {
        need('app_user.read')
        const found = extra().people.find((p) => ('phone' in by ? p.full_phone === by.phone : p.full_email === by.email.toLowerCase()))
        return found ? view(found) : null
      }),
    appUser: (id) => host.read('admin.appUser', () => view(person(id))),
    appUserDevices: (id, query) =>
      host.read('admin.appUserDevices', () => {
        const t = data()
        const n = Number(person(id).id.slice(-4))
        const mine = n === 1 ? ['toy-1', 'toy-2'] : n === 2 ? ['learn-1'] : n === 3 ? ['toy-3'] : []
        const items = t.devices.filter((d) => mine.includes(d.id)).map((d, i) => {
          const product = t.products.find((p) => p.id === d.product_id)!
          return {
            role: i === 0 ? ('owner' as const) : ('member' as const),
            device: {
              id: d.id, product_id: d.product_id, product_key: product.key, product_name: product.name, category: product.category,
              device_key: d.device_key, serial_number: d.serial_number, name: d.name, status: d.status, online: d.online,
              last_seen_at: d.last_seen_at, firmware_version: d.firmware_version, board_type: d.board_type, ip: d.ip, language: d.language,
              activated_at: d.activated_at, group_id: d.group_id, parent_id: d.parent_id, address: d.address, child_count: d.child_count,
              link_encrypted: d.link_encrypted, active_alarms: 0, alarm_severity: null, values: [], created_at: d.activated_at ?? ago(60),
            },
          }
        })
        return page(items, query)
      }),
    setAppUserStatus: (id, status) =>
      host.write('admin.setAppUserStatus', () => {
        need('app_user.manage')
        const p = person(id)
        p.status = status
        p.disabled_at = status === 'disabled' ? ago(0) : null
        record(status === 'disabled' ? 'app_user.disable' : 'app_user.enable', 'app_user', id)
        return view(p)
      }),
    eraseAppUser: (id, confirm) =>
      host.write('admin.erase', () => {
        need('app_user.erase')
        person(id)
        if (confirm !== id) throw invalid('confirm_user_id', 'not_allowed')
        const e = extra()
        e.people = e.people.filter((p) => p.id !== id)
        const gone = new Set(e.conversations.filter((c) => c.user_id === id).map((c) => c.id))
        e.conversations = e.conversations.filter((c) => !gone.has(c.id))
        for (const session of gone) e.messages.delete(session)
        record('app_user.erase', 'app_user', id, { at_user_request: true })
      }),

    conversations: (of, query) =>
      host.read('admin.conversations', () => {
        need('conversation.read')
        const found = extra().conversations.filter((c) => (!of.device_id || c.device_id === of.device_id) && (!of.user_id || c.user_id === of.user_id))
        return page(found, query)
      }),
    conversation: (id) =>
      host.read('admin.conversation', () => {
        need('conversation.read')
        const found = extra().conversations.find((c) => c.id === id)
        if (!found) throw new ApiError(404, 'chat.session_not_found')
        return found
      }),
    messages: (id, query) =>
      host.read('admin.messages', () => {
        need('conversation.read')
        record('conversation.read', 'chat_session', id)
        return page(extra().messages.get(id) ?? [], query)
      }),

    brands: () => host.read('admin.brands', () => extra().brands),
    updateBrand: (id, patch) =>
      host.write('admin.updateBrand', () => {
        need('brand.manage')
        const brand = extra().brands.find((b) => b.id === id)
        if (!brand) throw new ApiError(404, 'brand.not_found')
        const texts = [patch.activation_message, ...Object.values(patch.localized ?? {}).map((t) => t.activation_message)]
        if (texts.some((t) => t && /blocked|违禁/i.test(t))) throw refuse(422, 'brand.content_rejected')
        for (const key of ['support_url', 'privacy_url', 'terms_url'] as const) {
          if (patch[key] && !patch[key].startsWith('https://')) throw invalid(key)
        }
        Object.assign(brand, patch, { updated_at: ago(0) })
        const t = data()
        Object.assign(t.brand, { name: brand.name, primary_color: brand.primary_color, secondary_color: brand.secondary_color })
        record('brand.update', 'brand', id, { fields: Object.keys(patch) })
        return brand
      }),

    credentials: (query, platform) =>
      host.read('admin.credentials', () => {
        need('credential.read')
        return page(rowsOf(platform).filter((c) => !query.kind || c.kind === query.kind), query)
      }),
    createCredential: (input, platform) =>
      host.write('admin.createCredential', () => {
        need('credential.manage')
        const all = rowsOf(platform)
        if (all.some((c) => c.kind === input.kind && c.name === input.name)) throw refuse(409, 'credential.name_taken', 'name')
        checkAddresses(input.config)
        if (input.is_default) for (const c of all) if (c.kind === input.kind) c.is_default = false
        const made: Credential = {
          id: newId('cred'), kind: input.kind, provider: input.provider, name: input.name, enabled: input.enabled ?? true,
          is_default: input.is_default ?? false, languages: input.languages ?? [], secret_set: !!input.secret,
          config_fields: Object.keys(input.config ?? {}).sort(), created_at: ago(0), updated_at: ago(0), status: { state: 'untested' },
        }
        all.push(made)
        record('credential.create', 'credential', made.id)
        return made
      }),
    updateCredential: (id, patch, platform) =>
      host.write('admin.updateCredential', () => {
        need('credential.manage')
        const all = rowsOf(platform)
        const found = all.find((c) => c.id === id)
        if (!found) throw new ApiError(404, 'credential.not_found')
        if (patch.name && all.some((c) => c.id !== id && c.kind === found.kind && c.name === patch.name)) throw refuse(409, 'credential.name_taken', 'name')
        if (patch.config && found.secret_set && patch.secret === undefined) throw invalid('secret', 'required')
        checkAddresses(patch.config)
        if (patch.is_default) for (const c of all) if (c.kind === found.kind) c.is_default = false
        const { secret, config, ...rest } = patch
        Object.assign(found, rest, { updated_at: ago(0) })
        if (secret !== undefined) found.secret_set = secret !== ''
        if (config) found.config_fields = Object.keys(config).sort()
        if (secret !== undefined || config) found.status = { state: 'untested' }
        record('credential.update', 'credential', id)
        return found
      }),
    removeCredential: (id, platform) =>
      host.write('admin.removeCredential', () => {
        need('credential.manage')
        const all = rowsOf(platform)
        const at = all.findIndex((c) => c.id === id)
        if (at >= 0) all.splice(at, 1)
        record('credential.delete', 'credential', id)
      }),
    voiceSlots: (id, platform) =>
      host.read('admin.voiceSlots', () => {
        need('credential.read')
        return slotsOf(id, platform)
      }),
    setVoiceSlots: (id, speakerIds, platform) =>
      host.write('admin.setVoiceSlots', () => {
        need('credential.manage')
        if (speakerIds.some((s) => !/^[A-Za-z0-9_-]{1,64}$/.test(s)) || new Set(speakerIds).size !== speakerIds.length) {
          throw invalid('speaker_ids')
        }
        if (!slotsOf(id, platform).supported) throw refuse(409, 'credential.no_voice_slots')
        const taken = [...slotLists].some(([other, list]) => other !== id && list.some((s) => speakerIds.includes(s)))
        if (taken) throw refuse(409, 'credential.voice_slot_taken')
        slotLists.set(id, [...speakerIds])
        record('credential.voice_slots', 'provider_credential', id)
        return slotsOf(id, platform)
      }),
    serviceCatalog: () => host.read('admin.serviceCatalog', () => catalog),
    serviceOverview: (platform) =>
      host.read('admin.serviceOverview', () => {
        need('credential.read')
        if (platform) need('platform_service.manage')
        const allowed = !!tenantRecord(data()).platform_services
        return overview(platform ? [] : extra().credentials, platformCredentials, allowed, !!platform)
      }),
    testService: (input, platform) =>
      host.write('admin.testService', () => {
        need('credential.manage')
        const result = testService(rowsOf(platform), input)
        record('service.test', 'provider_credential', input.credential_id ?? '')
        return result
      }),
    tryConversation: (input) =>
      host.write('admin.tryConversation', () => {
        need('credential.manage')
        const heard = input.text ?? ''
        return {
          heard, reply: heard ? `OK: ${heard}` : '',
          stages: [{ stage: 'llm' as const, source: 'tenant' as const, provider: 'demo_model', duration_ms: 420, ok: true }],
        }
      }),
    systemStatus: () =>
      host.read('admin.systemStatus', () => {
        need('platform_service.manage')
        return system
      }),

    templates: (query) => host.read('admin.templates', () => page(data().agents.map(template), query)),
    createTemplate: (input) => host.write('admin.createTemplate', () => saveTemplate(input)),
    updateTemplate: (id, patch) => host.write('admin.updateTemplate', () => saveTemplate(patch, id)),
    removeTemplate: (id) =>
      host.write('admin.removeTemplate', () => {
        const t = data()
        for (const p of t.products) if (p.default_agent_id === id) p.default_agent_id = null
        for (const d of t.devices) if (d.agent_id === id) d.agent_id = null
        t.agents = t.agents.filter((a) => a.id !== id)
        record('agent.delete', 'agent', id)
      }),
    voices: (language) =>
      host.read('admin.voices', (): PresetVoice[] =>
        data()
          .voices.filter((v) => !language || v.language === language || v.language.startsWith(`${language}-`))
          .map((v) => ({ ...v, sample_url: '', tags: [] })),
      ),

    usage: (range) =>
      host.read('admin.usage', () => {
        const day = (offset: number) => new Date(Date.now() - offset * 86_400_000).toISOString().slice(0, 10)
        const to = range.to || day(0)
        const from = range.from || new Date(Date.parse(to) - 29 * 86_400_000).toISOString().slice(0, 10)
        const span = Math.round((Date.parse(to) - Date.parse(from)) / 86_400_000)
        if (span < 0 || span > 365) throw invalid('from', 'out_of_range')
        const active = data().agents.length > 0
        const days = Array.from({ length: span + 1 }, (_, i) => {
          const date = new Date(Date.parse(from) + i * 86_400_000).toISOString().slice(0, 10)
          const wave = 1 + ((Date.parse(date) / 86_400_000) % 7) / 7
          return {
            day: date,
            usage: active && date <= day(0)
              ? [
                  { kind: 'asr_seconds', quantity: Math.round(1800 * wave), platform_quantity: 0 },
                  { kind: 'tts_chars', quantity: Math.round(9200 * wave), platform_quantity: 0 },
                  { kind: 'llm_input_tokens', quantity: Math.round(41000 * wave), platform_quantity: 0 },
                  { kind: 'llm_output_tokens', quantity: Math.round(7300 * wave), platform_quantity: 0 },
                ]
              : [],
          }
        })
        const sums = new Map<string, number>()
        for (const d of days) for (const u of d.usage) sums.set(u.kind, (sums.get(u.kind) ?? 0) + u.quantity)
        return { from, to, timezone: data().tenant.timezone, days, totals: [...sums].map(([kind, quantity]) => ({ kind, quantity, platform_quantity: 0 })) }
      }),

    accounts: (query) =>
      host.read('admin.accounts', () => {
        need('account.read')
        const tenant = query.platform ? null : requestContext.tenantId
        return page(host.accounts.filter((a) => (a.tenant_id ?? null) === tenant), query)
      }),
    createAccount: (input: NewAccount, platform) =>
      host.write('admin.createAccount', () => {
        need('account.manage')
        if (host.accounts.some((a) => a.username === input.username)) throw refuse(409, 'account.username_taken', 'username')
        if (input.email && host.accounts.some((a) => a.email === input.email)) throw refuse(409, 'account.email_taken', 'email')
        const made: Account = {
          id: newId('acc'), tenant_id: platform ? null : requestContext.tenantId, username: input.username, email: input.email ?? null,
          role: input.role, status: 'active', last_login_at: null, created_at: ago(0), grants: [], permissions: permissionsOf(input.role, []),
        }
        host.accounts.push(made)
        record('account.create', 'account', made.id)
        return made
      }),
    updateAccount: (id, patch) =>
      host.write('admin.updateAccount', () => {
        need('account.manage')
        const account = accountById(id)
        if (id === host.me().id && (patch.role || patch.status)) throw new ApiError(409, 'account.self_change_not_allowed')
        if (patch.grants) {
          const given = patch.grants.filter((g) => !account.grants.includes(g))
          const taken = account.grants.filter((g) => !patch.grants!.includes(g))
          for (const permission of given) record('account.grant', 'account', id, { permission })
          for (const permission of taken) record('account.revoke', 'account', id, { permission })
        }
        Object.assign(account, patch)
        account.permissions = permissionsOf(account.role, account.grants)
        if (patch.role || patch.status) record('account.update', 'account', id, { fields: Object.keys(patch) })
        return account
      }),

    tenantRecords: (query) =>
      host.read('admin.tenants', () => {
        need('tenant.read')
        return page(host.tenants.map(tenantRecord), query)
      }),
    createTenant: (input) =>
      host.write('admin.createTenant', () => {
        need('tenant.manage')
        if (host.tenants.some((t) => t.tenant.slug === input.slug)) throw refuse(409, 'tenant.already_exists', 'slug')
        const tenant = {
          id: newId('ten'), name: input.name, slug: input.slug, status: 'active' as const,
          timezone: input.timezone || 'Asia/Shanghai', default_locale: input.locale || 'zh-CN',
        }
        const made = empty(tenant, { name: input.brand_name || input.name, logo_url: null, primary_color: '#2563eb', secondary_color: '#6d4ae0' })
        host.tenants.push(made)
        return tenantRecord(made)
      }),
    setPlatformServices: (id, allowed) =>
      host.write('admin.setPlatformServices', () => {
        need('tenant.manage')
        const found = host.tenants.find((t) => t.tenant.id === id)
        if (!found) throw new ApiError(404, 'tenant.not_found')
        const changed = tenantRecord(found)
        changed.platform_services = allowed
        return changed
      }),
    setTenantStatus: (id, status) =>
      host.write('admin.setTenantStatus', () => {
        need('tenant.manage')
        const found = host.tenants.find((t) => t.tenant.id === id)
        if (!found) throw new ApiError(404, 'tenant.not_found')
        found.tenant.status = status
        const record_ = tenantRecord(found)
        record_.status = status
        return record_
      }),
  }
}
