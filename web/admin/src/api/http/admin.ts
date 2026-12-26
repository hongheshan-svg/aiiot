// The administration pages on top of the admin API.
import type { AdminService, Cursored } from '../admin'
import type { HttpClient } from './client'
import type { Schemas } from './contract'

const paged = ({ cursor, limit }: Cursored) => ({ cursor, limit: limit ?? 20 })

export function createHttpAdmin(client: HttpClient): AdminService {
  return {
    overview: () => client.request('GET /overview', {}),
    auditLogs: (query) => client.request('GET /audit-logs', { query: { ...query, ...paged(query) } }),

    appUsers: (query) => client.request('GET /app-users', { query: { status: query.status, ...paged(query) } }),
    // The value goes in the body; it is never part of an address.
    lookupAppUser: async (by) => (await client.request('POST /app-users/lookup', { body: by })).items[0] ?? null,
    appUser: (id) => client.request('GET /app-users/{user_id}', { path: { user_id: id } }),
    appUserDevices: (id, query) => client.request('GET /app-users/{user_id}/devices', { path: { user_id: id }, query: paged(query) }),
    setAppUserStatus: (id, status) => client.request('PATCH /app-users/{user_id}', { path: { user_id: id }, body: { status } }),
    async eraseAppUser(id, confirm, attempt) {
      await client.request('POST /app-users/{user_id}/erase', { path: { user_id: id }, body: { confirm_user_id: confirm }, key: attempt })
    },

    conversations: (of, query) => client.request('GET /conversations', { query: { ...of, ...paged(query) } }),
    conversation: (id) => client.request('GET /conversations/{session_id}', { path: { session_id: id } }),
    messages: (id, query) => client.request('GET /conversations/{session_id}/messages', { path: { session_id: id }, query: paged(query) }),

    brands: () => client.all('GET /brands', {}),
    updateBrand: (id, body) => client.request('PATCH /brands/{brand_id}', { path: { brand_id: id }, body }),

    credentials: (query, platform) =>
      client.request(platform ? 'GET /platform/provider-credentials' : 'GET /provider-credentials', {
        query: { kind: query.kind, ...paged(query) }, noTenant: platform,
      }),
    createCredential: (body, platform) =>
      client.request(platform ? 'POST /platform/provider-credentials' : 'POST /provider-credentials', { body, idempotent: true, noTenant: platform }),
    updateCredential: (id, body, platform) =>
      client.request(platform ? 'PATCH /platform/provider-credentials/{credential_id}' : 'PATCH /provider-credentials/{credential_id}',
        { path: { credential_id: id }, body, noTenant: platform }),
    async removeCredential(id, platform) {
      await client.request(platform ? 'DELETE /platform/provider-credentials/{credential_id}' : 'DELETE /provider-credentials/{credential_id}',
        { path: { credential_id: id }, noTenant: platform })
    },
    voiceSlots: (id, platform) =>
      client.request(platform ? 'GET /platform/provider-credentials/{credential_id}/voice-slots' : 'GET /provider-credentials/{credential_id}/voice-slots',
        { path: { credential_id: id }, noTenant: platform }),
    setVoiceSlots: (id, speakerIds, platform) =>
      client.request(platform ? 'PUT /platform/provider-credentials/{credential_id}/voice-slots' : 'PUT /provider-credentials/{credential_id}/voice-slots',
        { path: { credential_id: id }, body: { speaker_ids: speakerIds }, noTenant: platform }),
    serviceCatalog: () => client.request('GET /services/catalog', {}),
    serviceOverview: (platform) =>
      platform ? client.request('GET /platform/services', { noTenant: true }) : client.request('GET /services', {}),
    // A call that costs money is sent once.
    testService: (body, platform) =>
      client.request(platform ? 'POST /platform/provider-credentials/test' : 'POST /provider-credentials/test', { body, once: true, noTenant: platform }),
    tryConversation: (body) => client.request('POST /services/try', { body, once: true }),
    systemStatus: () => client.request('GET /platform/system', { noTenant: true }),

    templates: (query) => client.request('GET /agent-templates', { query: paged(query) }),
    createTemplate: (body) => client.request('POST /agent-templates', { body, idempotent: true }),
    updateTemplate: (id, body) => client.request('PATCH /agent-templates/{agent_id}', { path: { agent_id: id }, body }),
    async removeTemplate(id) {
      await client.request('DELETE /agent-templates/{agent_id}', { path: { agent_id: id } })
    },
    voices: (language) => client.all('GET /voices', { query: { language: language || undefined } }),

    usage: (range) => client.request('GET /usage', { query: range }),

    accounts: (query) => client.request('GET /accounts', { query: paged(query), noTenant: query.platform }),
    createAccount: (body, platform) => client.request('POST /accounts', { body, idempotent: true, noTenant: platform }),
    updateAccount: (id, body: Schemas['AccountUpdate'], platform) =>
      client.request('PATCH /accounts/{account_id}', { path: { account_id: id }, body, noTenant: platform }),

    tenantRecords: (query) => client.request('GET /tenants', { query: paged(query) }),
    createTenant: (body) => client.request('POST /tenants', { body, idempotent: true }),
    setTenantStatus: (id, status) => client.request('PATCH /tenants/{tenant_id}', { path: { tenant_id: id }, body: { status } }),
    setPlatformServices: (id, allowed) => client.request('PATCH /tenants/{tenant_id}', { path: { tenant_id: id }, body: { platform_services: allowed } }),
  }
}
