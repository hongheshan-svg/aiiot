// Generated from api/openapi/admin-v1.yaml by tool/gen-api.mjs. Do not edit;
// run `pnpm gen:api` after the contract changes.

export type Schemas = {
  Id: string
  Problem: { type: string; title: string; status: number; detail?: string | null; code: Schemas['ErrorCode']; request_id?: string | null; errors?: Array<Schemas['FieldError']> }
  FieldError: { field: string; code: string; message?: string | null; detail?: string }
  ErrorCode: 'request.malformed' | 'request.validation_failed' | 'request.rate_limited' | 'request.idempotency_conflict' | 'request.unknown_route' | 'request.method_not_allowed' | 'server.internal' | 'server.unavailable' | 'auth.token_invalid' | 'auth.token_expired' | 'auth.refresh_token_invalid' | 'auth.account_disabled' | 'auth.invalid_credentials' | 'auth.too_many_attempts' | 'admin.permission_denied' | 'admin.tenant_required' | 'admin.tenant_header_not_allowed' | 'tenant.suspended' | 'tenant.not_found' | 'tenant.already_exists' | 'account.not_found' | 'account.username_taken' | 'account.email_taken' | 'account.role_not_allowed' | 'account.self_change_not_allowed' | 'account.last_platform_admin' | 'category.not_found' | 'category.key_taken' | 'category.in_use' | 'category.limit_reached' | 'product.not_found' | 'product.key_taken' | 'product.not_preregistered' | 'device.not_found' | 'device.already_exists' | 'device.bound' | 'device.has_devices_behind' | 'device.disabled' | 'device.nested_parent' | 'device.has_children' | 'device.address_taken' | 'device.protocol_mismatch' | 'device.not_behind_gateway' | 'device.already_bound' | 'device.behind_gateway' | 'device.watch_limit' | 'device.service_not_found' | 'group.not_found' | 'group.not_empty' | 'group.cycle' | 'group.too_deep' | 'alarm.not_found' | 'alarm_rule.not_found' | 'command.not_found' | 'command.not_cancellable' | 'app_user.not_found' | 'chat.session_not_found' | 'brand.not_found' | 'brand.content_rejected' | 'credential.not_found' | 'credential.name_taken' | 'credential.no_voice_slots' | 'credential.voice_slot_taken' | 'agent.not_found' | 'agent.content_rejected' | 'agent.voice_unavailable' | 'wake_word.not_found' | 'wake_word.exists' | 'wake_word.unsupported' | 'wake_model.not_found' | 'wake_model.exists' | 'wake_model.wrong_state' | 'wake_model.no_file' | 'wake_model.in_use' | 'wake_model.not_deliverable' | 'wake_recording.not_found' | 'upload.too_large' | 'firmware.not_found' | 'firmware.campaign_not_found' | 'firmware.already_exists' | 'firmware.too_large' | 'firmware.wrong_status' | 'firmware.unsupported' | 'firmware.behind_gateway' | 'firmware.not_newer' | 'firmware.wrong_device' | 'firmware.nothing_to_upgrade' | 'firmware.upgrade_in_progress' | 'firmware.unavailable'
  Role: 'platform_admin' | 'tenant_admin' | 'operator' | 'viewer'
  Password: string
  Username: string
  LoginRequest: { username: string; password: string }
  RefreshRequest: { refresh_token: string }
  TokenPair: { access_token: string; refresh_token: string; expires_in: number; account: Schemas['Account'] }
  Account: { id: Schemas['Id']; tenant_id?: Schemas['Id'] | null; username: Schemas['Username']; email?: string | null; role: Schemas['Role']; status: 'active' | 'disabled'; locale?: string | null; last_login_at?: string | null; created_at: string; grants: Array<Schemas['GrantablePermission']>; permissions: Array<string> }
  NewAccount: { username: Schemas['Username']; password: Schemas['Password']; role: Schemas['Role']; email?: string }
  AccountUpdate: { role?: Schemas['Role']; status?: 'active' | 'disabled'; grants?: Array<Schemas['GrantablePermission']> }
  ClaimCodeState: { state: 'active' | 'expired' | 'used' | 'revoked'; expires_at: string | null }
  DeviceMessageWatching: { content: boolean; withheld?: 'owner_disabled'; online: boolean; expires_at: string }
  DeviceMessages: { items: Array<Schemas['DeviceMessage']> }
  DeviceMessage: { at: string; direction?: 'up' | 'down'; transport?: string; kind: 'check_in' | 'activation' | 'connect' | 'disconnect' | 'hello' | 'listen' | 'text' | 'tool' | 'property' | 'command' | 'result' | 'firmware' | 'presence' | 'control' | 'audio' | 'frame' | 'error'; name?: string; size?: number; sub?: string; hex?: string; audio?: { frames: number; bytes: number; duration_ms: number }; body?: unknown }
  DeviceMessagesSkipped: { count: number }
  DeviceMessagesEnd: { reason: 'expired' | 'device_changed' | 'device_gone' | 'permission' | 'server' }
  GrantablePermission: 'conversation.read' | 'wake_recording.export'
  AccountList: { items: Array<Schemas['Account']>; next_cursor: string }
  ProfileUpdate: { locale?: string }
  PasswordChange: { old_password: string; new_password: Schemas['Password'] }
  PasswordReset: { password: Schemas['Password'] }
  Tenant: { platform_services: boolean; id: Schemas['Id']; name: string; slug: string; status: 'active' | 'suspended'; timezone: string; default_locale: string; created_at: string }
  TenantList: { items: Array<Schemas['Tenant']>; next_cursor: string }
  NewTenant: { name: string; slug: string; brand_name?: string; app_key?: string; timezone?: string; locale?: string }
  TenantUpdate: { platform_services?: boolean; status?: 'active' | 'suspended' }
  Context: { may_set_vendor_address?: boolean; account: Schemas['Account']; permissions: Array<string>; tenant?: Schemas['TenantContext'] | null; categories: Array<Schemas['Category']>; provisioning_modes: Array<string> }
  TenantContext: { platform_services: boolean; id: Schemas['Id']; name: string; slug: string; status: 'active' | 'suspended'; timezone: string; default_locale: string; created_at: string; brands: Array<Schemas['Brand']> }
  Brand: { id: Schemas['Id']; name: string; app_key: string }
  Category: { custom?: boolean; icon?: string; color?: string; display_name?: string; name: string; protocol?: string | null; capabilities: Array<string>; provisioning: string }
  ThingModel: { properties: Array<Schemas['Property']>; events: Array<Schemas['Event']>; services: Array<Schemas['Service']> }
  Property: { id: string; name?: string; type: 'bool' | 'int' | 'float' | 'string' | 'enum' | 'json'; access: 'r' | 'rw'; min?: number; max?: number; step?: number; unit?: string; options?: Array<Schemas['Option']>; read?: Schemas['PropertyRead']; write?: Schemas['PropertyWriteMapping'] }
  PropertyRead: { service: string; path?: string }
  PropertyWriteMapping: { service: string; argument: string }
  Option: { value: string; name?: string }
  Event: { id: string; name?: string; params?: unknown }
  Service: { id: string; name?: string; source?: string; description?: string; input_schema?: Record<string, unknown>; hidden?: boolean; user_only?: boolean }
  DeviceService: { id: string; name?: string; source?: string; description?: string; input_schema?: Record<string, unknown>; hidden?: boolean; user_only?: boolean; origin: 'declared' | 'discovered' | 'both' }
  Failure: { code: string; at: string }
  ThingModelInput: Record<string, unknown>
  DisplayText: Record<string, string>
  ProductDisplaySettings: { module?: string; icon?: string; accent_color?: string; words?: { thing?: Schemas['DisplayText']; bind?: Schemas['DisplayText']; unbind?: Schemas['DisplayText'] }; card?: Array<string>; sections?: Array<Schemas['DisplaySectionSettings']>; properties?: Record<string, { confirm?: boolean; name?: Schemas['DisplayText']; options?: Record<string, Schemas['DisplayText']> }>; services?: Record<string, { widget?: 'button' | 'form'; confirm?: boolean; name?: Schemas['DisplayText']; description?: Record<string, string>; arguments?: Record<string, Schemas['DisplayText']> }> }
  DisplaySectionSettings: { title: Schemas['DisplayText']; properties?: Array<string>; services?: Array<string>; trend?: boolean }
  ClaimCodeRequest: { expires_in_seconds?: number }
  ClaimCodeBatch: { device_ids: Array<string>; expires_in_seconds?: number }
  ClaimCode: { device_id: string; device_key: string; code: string; expires_at: string | null }
  ClaimCodeList: { items: Array<Schemas['ClaimCode']> }
  PropertyHint: { list?: boolean; key?: boolean; widget?: '' | 'number' | 'gauge' | 'switch' | 'state' }
  Presentation: Record<string, Schemas['PropertyHint']>
  Catalog: { categories: Array<Schemas['Kind']>; protocols: Array<Schemas['Protocol']>; capabilities: Array<Schemas['CapabilityEntry']>; provisioning_modes: Array<string> }
  Kind: { key: string; name?: string; protocol: string | null; capabilities: Array<string>; provisioning: string; thing_model: Schemas['ThingModel']; custom?: boolean; icon?: string; color?: string; id?: Schemas['Id']; names?: Record<string, string> }
  Protocol: { takes_firmware: boolean; key: string; name?: string; checks_config: boolean; checks_thing_model: boolean; checks_addresses: boolean; fixed_key_format: boolean; describes_connection: boolean; transports?: Array<string>; unserved_transports?: Array<string>; behind_gateway?: boolean; config_kind?: string }
  CapabilityEntry: { key: string; name?: string }
  ConnectionInfo: { name: string; value: string }
  Product: { takes_firmware: boolean; id: Schemas['Id']; key: string; name: string; category: string; protocol: string; capabilities: Array<string>; provisioning: string; status: 'active' | 'disabled'; require_proof: boolean; allow_plaintext_control: boolean; is_default: boolean; board_types: Array<string>; thing_model: Schemas['ThingModel']; protocol_config: Record<string, unknown>; presentation: Schemas['Presentation']; device_count: number; connection?: Array<Schemas['ConnectionInfo']>; created_at: string; updated_at: string }
  ProductList: { items: Array<Schemas['Product']>; next_cursor: string }
  AppliedDefaults: { product: Schemas['Product']; added: Schemas['AddedDefaults'] }
  AddedDefaults: { capabilities: Array<string>; properties: Array<string>; reads: Array<string>; writes: Array<string>; services: Array<string> }
  NewProduct: { name: string; category: string; key?: string; protocol?: string; capabilities?: Array<string>; provisioning?: string; board_types?: Array<string>; thing_model?: Schemas['ThingModelInput']; protocol_config?: Record<string, unknown>; presentation?: Schemas['Presentation']; require_proof?: boolean; allow_plaintext_control?: boolean; is_default?: boolean }
  ProductUpdate: { name?: string; status?: 'active' | 'disabled'; require_proof?: boolean; allow_plaintext_control?: boolean; is_default?: boolean; board_types?: Array<string>; thing_model?: Schemas['ThingModelInput']; protocol_config?: Record<string, unknown>; presentation?: Schemas['Presentation'] }
  Device: { id: Schemas['Id']; product_id: Schemas['Id']; product_key: string; product_name: string; category: string; device_key: string; serial_number: string; name: string; status: 'inactive' | 'active' | 'disabled'; online: boolean; last_seen_at: string | null; firmware_version: string; board_type: string; ip: string; language: string; activated_at: string | null; group_id: Schemas['Id'] | null; parent_id: Schemas['Id'] | null; address: string; child_count: number; link_encrypted: boolean | null; active_alarms: number; alarm_severity: 'info' | 'warning' | 'critical' | null; values: Array<Schemas['Value']>; created_at: string; children_online?: number; bound?: boolean }
  DeviceDetail: { id: Schemas['Id']; product_id: Schemas['Id']; product_key: string; product_name: string; category: string; device_key: string; serial_number: string; name: string; status: 'inactive' | 'active' | 'disabled'; online: boolean; last_seen_at: string | null; firmware_version: string; board_type: string; ip: string; language: string; activated_at: string | null; group_id: Schemas['Id'] | null; parent_id: Schemas['Id'] | null; address: string; child_count: number; link_encrypted: boolean | null; active_alarms: number; alarm_severity: 'info' | 'warning' | 'critical' | null; values: Array<Schemas['Value']>; created_at: string; parent: Schemas['DeviceRef'] | null; protocol_config: Record<string, unknown>; services?: Array<Schemas['DeviceService']>; tools_discovered_at?: string | null; children_online?: number; bound?: boolean; claim_code?: Schemas['ClaimCodeState'] | null }
  DeviceRef: { id: Schemas['Id']; name: string; device_key: string; online: boolean }
  DeviceList: { items: Array<Schemas['Device']>; next_cursor: string; total: number }
  NewDevice: { product_id: Schemas['Id']; device_key: string; serial_number?: string; name?: string; group_id?: Schemas['Id']; parent_id?: Schemas['Id']; address?: string; protocol_config?: Record<string, unknown> }
  DeviceUpdate: { name?: string; status?: 'active' | 'disabled'; group_id?: string; protocol_config?: Record<string, unknown> }
  DeviceMove: { parent_id: string; address: string; confirm?: string }
  Value: { property: string; value: unknown; at: string; quality: string }
  LatestValues: { items: Array<Schemas['Value']>; failed?: Record<string, Schemas['Failure']> }
  Point: { at: string; value: unknown; quality: string }
  History: { property: string; from: string; to: string; points: Array<Schemas['Point']>; truncated: boolean }
  Bucket: { start: string; count: number; bad: number; min: number | null; max: number | null; avg: number | null; first: number | null; last: number | null }
  Buckets: { property: string; from: string; to: string; width_seconds: number; buckets: Array<Schemas['Bucket']> }
  PropertyWrite: { values: Record<string, unknown>; ttl_seconds?: number; wait_seconds?: number }
  ServiceInvocation: { arguments?: Record<string, unknown>; ttl_seconds?: number; wait_seconds?: number }
  Command: { id: Schemas['Id']; device_id: Schemas['Id']; kind: 'property_set' | 'service'; service?: string; arguments: Record<string, unknown>; outcome: 'applied' | 'mismatch' | 'queued' | 'refused' | 'unknown' | 'expired' | 'cancelled'; error_code?: string; error?: string; result?: unknown; created_at: string; expires_at: string; sent_at?: string | null; finished_at?: string | null; created_by?: string }
  CommandList: { items: Array<Schemas['Command']>; next_cursor: string }
  AlarmPush: { sent: number; failed: number; waiting: number }
  Alarm: { push: Schemas['AlarmPush']; id: Schemas['Id']; rule_id: Schemas['Id'] | null; device_id: Schemas['Id']; device_name: string; device_key: string; product_id: Schemas['Id']; category: string; property: string; property_name: string; unit: string; severity: 'info' | 'warning' | 'critical'; active: boolean; value: number; count: number; first_at: string; last_at: string; cleared_at: string | null; acknowledged_at: string | null; acknowledged_by: string }
  AlarmList: { items: Array<Schemas['Alarm']>; next_cursor: string; total: number }
  AlarmRule: { id: Schemas['Id']; product_id: Schemas['Id']; device_id: Schemas['Id'] | null; property: string; comparison: '>' | '>=' | '<' | '<='; threshold: number; clear_threshold: number; severity: 'info' | 'warning' | 'critical'; enabled: boolean; created_at: string; updated_at: string }
  AlarmRuleList: { items: Array<Schemas['AlarmRule']>; next_cursor: string }
  NewAlarmRule: { product_id: Schemas['Id']; device_id?: Schemas['Id']; property: string; comparison: '>' | '>=' | '<' | '<='; threshold: number; clear_threshold?: number; severity?: 'info' | 'warning' | 'critical'; enabled?: boolean }
  AlarmRuleUpdate: { comparison?: '>' | '>=' | '<' | '<='; threshold?: number; clear_threshold?: number; severity?: 'info' | 'warning' | 'critical'; enabled?: boolean }
  Group: { id: Schemas['Id']; parent_id: Schemas['Id'] | null; name: string; kind: string; child_count: number; device_count: number; created_at: string }
  GroupDetail: { id: Schemas['Id']; parent_id: Schemas['Id'] | null; name: string; kind: string; child_count: number; device_count: number; created_at: string; path: Array<Schemas['GroupRef']> }
  GroupRef: { id: Schemas['Id']; name: string }
  GroupList: { items: Array<Schemas['Group']>; next_cursor: string }
  NewGroup: { name: string; kind?: string; parent_id?: Schemas['Id'] }
  GroupUpdate: { name?: string; kind?: string; parent_id?: string }
  GroupAssignment: { device_ids: Array<Schemas['Id']> }
  DeviceCounts: { total: number; activated: number; online: number; added_last_7_days: number }
  AlarmCounts: { info: number; warning: number; critical: number }
  CategoryFigures: { category: string; devices: Schemas['DeviceCounts']; active_alarms: Schemas['AlarmCounts'] }
  ProductFigures: { product_id: Schemas['Id']; name: string; category: string; devices: Schemas['DeviceCounts']; active_alarms: Schemas['AlarmCounts'] }
  Overview: { devices: Schemas['DeviceCounts']; active_alarms: Schemas['AlarmCounts']; categories: Array<Schemas['CategoryFigures']>; products: Array<Schemas['ProductFigures']>; products_total?: number }
  AuditEntry: { id: Schemas['Id']; created_at: string; actor_type: 'admin' | 'user' | 'system'; actor_id: string; actor_name: string; action: string; target_type: string; target_id: string; outcome: 'success' | 'failure'; ip: string; detail: Record<string, unknown> }
  AuditList: { items: Array<Schemas['AuditEntry']>; next_cursor: string }
  AppUser: { id: Schemas['Id']; nickname: string; phone: string | null; email: string | null; status: 'active' | 'disabled'; locale: string; country: string; device_count: number; disabled_at: string | null; last_login_at: string | null; created_at: string }
  AppUserList: { items: Array<Schemas['AppUser']>; next_cursor: string }
  AppUserUpdate: { status: 'active' | 'disabled' }
  AppUserLookup: { phone?: string; email?: string }
  AppUserErasure: { confirm_user_id: string }
  AppUserDevice: { role: 'owner' | 'member'; device: Schemas['Device'] }
  AppUserDeviceList: { items: Array<Schemas['AppUserDevice']>; next_cursor: string }
  Conversation: { id: Schemas['Id']; device_id: Schemas['Id']; device_name: string; device_key: string; user_id: Schemas['Id'] | null; agent_id: Schemas['Id'] | null; agent_name: string; started_at: string; ended_at: string | null; turn_count: number }
  ConversationList: { items: Array<Schemas['Conversation']>; next_cursor: string }
  Transcript: { id: Schemas['Id']; role: 'user' | 'assistant' | 'tool'; text: string; emotion: string; tool_name: string; created_at: string; truncated?: boolean }
  TranscriptList: { items: Array<Schemas['Transcript']>; next_cursor: string }
  BrandText: { name?: string; activation_message?: string; terms_url?: string; privacy_url?: string; support_url?: string }
  Region: { code: string; name: string; api_base_url: string }
  VoiceSlots: { supported: boolean; speaker_ids: Array<string>; total: number; used: number; free: number; spent: number; retired: number }
  VoiceSlotList: { speaker_ids: Array<string> }
  BrandSettings: { id: Schemas['Id']; app_key: string; logo_url: string; custom_domain: string | null; name: string; primary_color: string; secondary_color: string; dark_mode: 'system' | 'light' | 'dark'; activation_message: string; support_url: string; privacy_url: string; terms_url: string; terms_version: string; features: Array<'blufi' | 'custom_agents' | 'voice_clone' | 'voiceprint'>; login_methods: Array<'sms' | 'email'>; default_locale: string; supported_locales: Array<string>; localized: Record<string, Schemas['BrandText']>; phone_calling_codes: Array<string>; regions: Array<Schemas['Region']>; voice_clone_limit: number; updated_at: string }
  BrandSettingsList: { items: Array<Schemas['BrandSettings']>; next_cursor: string }
  BrandUpdate: { name?: string; primary_color?: string; secondary_color?: string; dark_mode?: 'system' | 'light' | 'dark'; activation_message?: string; support_url?: string; privacy_url?: string; terms_url?: string; terms_version?: string; features?: Array<'blufi' | 'custom_agents' | 'voice_clone' | 'voiceprint'>; login_methods?: Array<'sms' | 'email'>; default_locale?: string; supported_locales?: Array<string>; localized?: Record<string, Schemas['BrandText']>; phone_calling_codes?: Array<string>; regions?: Array<Schemas['Region']>; voice_clone_limit?: number }
  Credential: { status: Schemas['CredentialStatus']; id: Schemas['Id']; kind: 'asr' | 'llm' | 'tts' | 'vision' | 'speaker' | 'sms' | 'email' | 'push'; provider: string; name: string; enabled: boolean; is_default: boolean; languages: Array<string>; secret_set: boolean; config_fields: Array<string>; created_at: string; updated_at: string }
  CredentialList: { items: Array<Schemas['Credential']>; next_cursor: string }
  NewCredential: { kind: 'asr' | 'llm' | 'tts' | 'vision' | 'speaker' | 'sms' | 'email' | 'push'; provider: string; name: string; config?: Record<string, unknown>; secret?: string; enabled?: boolean; is_default?: boolean; languages?: Array<string> }
  CredentialUpdate: { name?: string; config?: Record<string, unknown>; secret?: string; enabled?: boolean; is_default?: boolean; languages?: Array<string> }
  AgentTemplate: { id: Schemas['Id']; name: string; avatar_url: string; description: string; persona_prompt: string; greeting: string; language: string; voice_id: Schemas['Id'] | null; memory_enabled: boolean; created_at: string; updated_at: string; instant_reply?: boolean; wake_reply?: boolean }
  AgentTemplateList: { items: Array<Schemas['AgentTemplate']>; next_cursor: string }
  NewAgentTemplate: { name: string; avatar_url?: string; description?: string; persona_prompt: string; greeting?: string; language?: string; memory_enabled?: boolean; voice_id?: string; instant_reply?: boolean; wake_reply?: boolean }
  AgentTemplateUpdate: { name?: string; avatar_url?: string; description?: string; persona_prompt?: string; greeting?: string; language?: string; memory_enabled?: boolean; voice_id?: string; instant_reply?: boolean; wake_reply?: boolean }
  PresetVoice: { id: Schemas['Id']; name: string; gender: 'female' | 'male' | 'child' | 'neutral'; language: string; sample_url: string; tags: Array<string> }
  PresetVoiceList: { items: Array<Schemas['PresetVoice']>; next_cursor: string }
  UsageAmount: { kind: string; quantity: number; platform_quantity: number }
  UsageDay: { day: string; usage: Array<Schemas['UsageAmount']> }
  Usage: { from: string; to: string; timezone: string; days: Array<Schemas['UsageDay']>; totals: Array<Schemas['UsageAmount']> }
  CategoryOwn: { id: Schemas['Id']; key: string; names: Record<string, string>; icon: string; color: string; created_at: string; updated_at: string }
  CategoryOwnList: { items: Array<Schemas['CategoryOwn']>; next_cursor: string }
  NewCategory: { key: string; names: Record<string, string>; icon?: string; color?: string }
  CategoryOwnUpdate: { names?: Record<string, string>; icon?: string; color?: string }
  DeviceConfirmation: { confirm?: string }
  DeviceRemoval: { bindings: number; conversations: number; messages: number; recordings: number; commands: number }
  DeviceImportRow: { product_key?: string; device_key?: string; serial_number?: string; name?: string; group_id?: string; gateway_key?: string; gateway_product_key?: string; address?: string; protocol_config?: Record<string, unknown> }
  DeviceImport: { product_key?: string; dry_run?: boolean; devices?: Array<Schemas['DeviceImportRow']>; csv?: string }
  DeviceImportError: { row: number; field?: string; code: string; detail?: string }
  DeviceImportReport: { dry_run: boolean; total: number; valid: number; imported: number; errors: Array<Schemas['DeviceImportError']> }
  GroupNode: { id: Schemas['Id']; parent_id: Schemas['Id'] | null; name: string; kind: string; device_count: number; subtree_device_count: number; subtree_online_count: number; subtree_alarmed_count: number }
  GroupTree: { items: Array<Schemas['GroupNode']>; next_cursor: string; total: number; ungrouped_device_count: number }
  CredentialStatus: { state: 'untested' | 'ok' | 'failing'; tested_at?: string; ok_since?: string; reason?: Schemas['ServiceReason'] }
  ServiceReason: 'wrong_key' | 'no_permission' | 'wrong_address' | 'quota' | 'network' | 'timeout' | 'unavailable' | 'invalid' | 'bad_response' | 'unsupported' | 'failed' | 'not_configured'
  ServiceText: Record<string, string>
  ServiceField: { id: string; type: 'string' | 'integer' | 'number' | 'boolean' | 'choice' | 'url' | 'host' | 'object'; secret: boolean; required: boolean; default?: unknown; choices?: Array<{ value: string; name: Schemas['ServiceText'] }>; name: Schemas['ServiceText']; help?: Schemas['ServiceText']; schemes?: Array<string> }
  ServiceProvider: { name: string; title: Schemas['ServiceText']; purpose: Schemas['ServiceText']; testable: boolean; fields: Array<Schemas['ServiceField']> }
  ServiceCatalog: { kinds: Array<{ kind: 'asr' | 'llm' | 'tts' | 'vision' | 'speaker' | 'sms' | 'email' | 'push'; providers: Array<Schemas['ServiceProvider']> }> }
  ServiceState: { kind: 'asr' | 'llm' | 'tts' | 'vision' | 'speaker' | 'sms' | 'email' | 'push'; providers: boolean; source: 'tenant' | 'platform' | 'development' | 'none'; state: 'not_configured' | 'disabled' | 'untested' | 'ok' | 'failing'; provider?: string; reason?: Schemas['ServiceReason']; tested_at?: string; ok_since?: string }
  ServiceFeature: { feature: 'conversation' | 'vision' | 'voiceprint' | 'sms_sign_in' | 'email' | 'push'; ready: boolean; missing: Array<string> }
  ServiceOverview: { platform_allowed: boolean; kinds: Array<Schemas['ServiceState']>; features: Array<Schemas['ServiceFeature']> }
  SystemStatus: { components: Array<{ component: string; driver: string; healthy: boolean }> }
  ServiceTest: { credential_id?: Schemas['Id']; kind?: 'asr' | 'llm' | 'tts' | 'vision' | 'speaker' | 'sms' | 'email' | 'push'; provider?: string; config?: Record<string, unknown>; secret?: string; to?: string; voice?: string; language?: string; audio?: string }
  ServiceTestResult: { ok: boolean; reason?: Schemas['ServiceReason']; message?: string; duration_ms: number; first_ms?: number; too_slow?: boolean; text?: string; audio?: string; saved: boolean; tested_at: string }
  ServiceTry: { agent_id?: Schemas['Id']; language?: string; text?: string; audio?: string }
  ServiceTryStage: { stage: 'asr' | 'llm' | 'tts'; source: 'tenant' | 'platform'; provider?: string; duration_ms: number; first_ms?: number; too_slow?: boolean; ok: boolean; reason?: Schemas['ServiceReason']; message?: string }
  ServiceTryResult: { heard: string; reply: string; stages: Array<Schemas['ServiceTryStage']>; too_slow?: boolean; audio?: string }
  WakeModel: { id: Schemas['Id']; wake_word_id: Schemas['Id']; version: string; engine: string; chip: string; notes: string; state: 'draft' | 'released' | 'withdrawn'; size: number; sha256: string; created_at: string; updated_at: string }
  WakeWord: { id: Schemas['Id']; product_id: Schemas['Id']; text: string; language: string; status: 'active' | 'retired'; models: Array<Schemas['WakeModel']>; created_at: string }
  WakeWordList: { items: Array<Schemas['WakeWord']> }
  NewWakeWord: { text: string; language: string }
  WakeWordUpdate: { status: 'active' | 'retired' }
  NewWakeModel: { version: string; engine: string; chip: string; notes?: string }
  WakeModelUpdate: { state?: 'draft' | 'released' | 'withdrawn'; notes?: string }
  WakeSettings: { model_id: string | null; sensitivity: 'low' | 'medium' | 'high'; second_check: boolean }
  WakeCounts: { wakes: number; followed_by_speech: number; followed_by_nothing: number; second_check_accepted: number; second_check_rejected: number; second_check_failed: number }
  WakeStatRow: { day: string; model_version: string; firmware_version: string; sensitivity: string; wakes: number; followed_by_speech: number; followed_by_nothing: number; second_check_accepted: number; second_check_rejected: number; second_check_failed: number }
  WakeStatistics: { from: string; to: string; items: Array<Schemas['WakeStatRow']>; totals: Schemas['WakeCounts'] }
  WakeRecordingCounts: { consenting_devices: number; second_check_devices: number; recordings: number; bytes: number }
  WakeSample: { id: Schemas['Id']; language: string; model_version: string; sensitivity: string; duration_ms: number; created_at: string; expires_at: string; audio?: string }
  WakeSampleList: { items: Array<Schemas['WakeSample']>; next_cursor: string }
  WakeDelivery: { ttl_seconds?: number; wait_seconds?: number }
  Firmware: { id: Schemas['Id']; product_id: Schemas['Id']; version: string; component: string; board_type: string; kind: 'esp' | 'binary'; chip: string; project_name: string; min_version: string; size: number; sha256: string; release_notes: Record<string, string>; status: 'draft' | 'released' | 'withdrawn'; released_at: string | null; created_at: string }
  FirmwareList: { items: Array<Schemas['Firmware']>; next_cursor: string }
  FirmwareUpload: { file: string; product_id: Schemas['Id']; version: string; component?: string; board_type?: string; kind?: 'esp' | 'binary'; chip?: string; project_name?: string; min_version?: string; release_notes?: string }
  FirmwareUpdate: { release_notes: Record<string, string> }
  FirmwareCampaign: { id: Schemas['Id']; name: string; firmware: Schemas['Firmware']; target: 'all' | 'percent' | 'devices'; percent: number; device_ids: Array<Schemas['Id']>; reinstall: boolean; restart: boolean; window_start: string; window_end: string; timezone: string; failure_percent: number; failure_minimum: number; status: 'draft' | 'running' | 'paused' | 'done'; pause_reason: string; started_at: string | null; finished_at: string | null; created_at: string; progress?: Schemas['FirmwareProgress'] }
  FirmwareProgress: { pending: number; offered: number; downloading: number; succeeded: number; failed: number; cancelled: number; tried: number; unsuccessful: number; unverified: number; insecure_link: number; unusable_address: number; failures: Record<string, number> }
  FirmwareCampaignList: { items: Array<Schemas['FirmwareCampaign']>; next_cursor: string }
  NewFirmwareCampaign: { name?: string; firmware_id: Schemas['Id']; target: 'all' | 'percent' | 'devices'; percent?: number; device_ids?: Array<Schemas['Id']>; reinstall?: boolean; restart?: boolean; window_start?: string; window_end?: string; timezone?: string; failure_percent?: number; failure_minimum?: number }
  FirmwareCampaignUpdate: { name?: string; percent?: number; failure_percent?: number; failure_minimum?: number }
  FirmwareUpgradeState: 'pending' | 'offered' | 'downloading' | 'succeeded' | 'unverified' | 'failed' | 'cancelled'
  FirmwareUpgrade: { id: Schemas['Id']; device_id: Schemas['Id']; firmware_id: Schemas['Id']; campaign_id: Schemas['Id'] | null; component: string; source: 'campaign' | 'owner' | 'operator'; from_version: string; to_version: string; status: Schemas['FirmwareUpgradeState']; force: boolean; attempts: number; error: string; requested_at: string; restarted_at: string | null; offered_at: string | null; finished_at: string | null }
  FirmwareUpgradeList: { items: Array<Schemas['FirmwareUpgrade']>; next_cursor: string }
  DeviceFirmwareState: { available: Array<Schemas['Firmware']>; blocked: '' | 'disabled' | 'not_active' | 'behind_gateway' | 'unsupported' | 'no_version' | 'insecure_link' | 'unusable_address' | 'given_up' | 'campaign_paused' | 'outside_window'; version: string; board_type: string; components: Record<string, string>; upgrades: Array<Schemas['FirmwareUpgrade']> }
  FirmwareLimits: { max_size: number }
  FirmwareVersionCount: { product_id: Schemas['Id']; component: string; board_type: string; version: string; devices: number }
  FirmwareVersionList: { items: Array<Schemas['FirmwareVersionCount']> }
  FirmwareUpgradeRequest: { firmware_id?: Schemas['Id']; reinstall?: boolean }
}

export type Operations = {
  'POST /auth/login': {
    query: never
    body: Schemas['LoginRequest']
    response: Schemas['TokenPair']
  }
  'POST /auth/refresh': {
    query: never
    body: Schemas['RefreshRequest']
    response: Schemas['TokenPair']
  }
  'POST /auth/logout': {
    query: never
    body: Schemas['RefreshRequest']
    response: void
  }
  'GET /me': {
    query: never
    body: never
    response: Schemas['Account']
  }
  'PATCH /me': {
    query: never
    body: Schemas['ProfileUpdate']
    response: Schemas['Account']
  }
  'PUT /me/password': {
    query: never
    body: Schemas['PasswordChange']
    response: void
  }
  'GET /context': {
    query: never
    body: never
    response: Schemas['Context']
  }
  'GET /tenants': {
    query: { limit?: number; cursor?: string }
    body: never
    response: Schemas['TenantList']
  }
  'POST /tenants': {
    query: never
    body: Schemas['NewTenant']
    response: Schemas['Tenant']
  }
  'PATCH /tenants/{tenant_id}': {
    query: never
    body: Schemas['TenantUpdate']
    response: Schemas['Tenant']
  }
  'GET /accounts': {
    query: { limit?: number; cursor?: string }
    body: never
    response: Schemas['AccountList']
  }
  'POST /accounts': {
    query: never
    body: Schemas['NewAccount']
    response: Schemas['Account']
  }
  'PATCH /accounts/{account_id}': {
    query: never
    body: Schemas['AccountUpdate']
    response: Schemas['Account']
  }
  'PUT /accounts/{account_id}/password': {
    query: never
    body: Schemas['PasswordReset']
    response: void
  }
  'GET /catalog': {
    query: never
    body: never
    response: Schemas['Catalog']
  }
  'GET /categories': {
    query: { limit?: number; cursor?: string }
    body: never
    response: Schemas['CategoryOwnList']
  }
  'POST /categories': {
    query: never
    body: Schemas['NewCategory']
    response: Schemas['CategoryOwn']
  }
  'PATCH /categories/{category_id}': {
    query: never
    body: Schemas['CategoryOwnUpdate']
    response: Schemas['CategoryOwn']
  }
  'DELETE /categories/{category_id}': {
    query: never
    body: never
    response: void
  }
  'GET /products': {
    query: { limit?: number; cursor?: string; category?: string; status?: 'active' | 'disabled'; q?: string }
    body: never
    response: Schemas['ProductList']
  }
  'POST /products': {
    query: never
    body: Schemas['NewProduct']
    response: Schemas['Product']
  }
  'GET /products/{product_id}': {
    query: never
    body: never
    response: Schemas['Product']
  }
  'PATCH /products/{product_id}': {
    query: never
    body: Schemas['ProductUpdate']
    response: Schemas['Product']
  }
  'POST /products/{product_id}/apply-category-defaults': {
    query: never
    body: never
    response: Schemas['AppliedDefaults']
  }
  'GET /devices': {
    query: { limit?: number; cursor?: string; product_id?: Schemas['Id']; category?: string; status?: 'inactive' | 'active' | 'disabled'; online?: boolean; parent_id?: Schemas['Id']; behind_gateway?: boolean; group_id?: Schemas['Id']; q?: string; sort?: 'created' | 'name' | 'address' | 'last_seen'; order?: 'asc' | 'desc'; alarm?: 'any' | 'info' | 'warning' | 'critical' | 'unacknowledged' | 'none'; answering?: boolean; include_subgroups?: boolean; ungrouped?: boolean; bound?: boolean }
    body: never
    response: Schemas['DeviceList']
  }
  'POST /devices': {
    query: never
    body: Schemas['NewDevice']
    response: Schemas['DeviceDetail']
  }
  'POST /devices/import': {
    query: never
    body: Schemas['DeviceImport']
    response: Schemas['DeviceImportReport']
  }
  'GET /devices/{device_id}': {
    query: never
    body: never
    response: Schemas['DeviceDetail']
  }
  'PATCH /devices/{device_id}': {
    query: never
    body: Schemas['DeviceUpdate']
    response: Schemas['DeviceDetail']
  }
  'GET /devices/{device_id}/messages': {
    query: never
    body: never
    response: string
  }
  'POST /devices/{device_id}/reset': {
    query: never
    body: Schemas['DeviceConfirmation']
    response: Schemas['DeviceRemoval']
  }
  'POST /devices/{device_id}/delete': {
    query: never
    body: Schemas['DeviceConfirmation']
    response: Schemas['DeviceRemoval']
  }
  'PUT /devices/{device_id}/parent': {
    query: never
    body: Schemas['DeviceMove']
    response: Schemas['DeviceDetail']
  }
  'GET /devices/{device_id}/data': {
    query: never
    body: never
    response: Schemas['LatestValues']
  }
  'GET /devices/{device_id}/history': {
    query: { property: string; from?: string; to?: string; limit?: number }
    body: never
    response: Schemas['History']
  }
  'GET /devices/{device_id}/history/buckets': {
    query: { property: string; from?: string; to?: string; width: number }
    body: never
    response: Schemas['Buckets']
  }
  'POST /devices/{device_id}/properties': {
    query: never
    body: Schemas['PropertyWrite']
    response: Schemas['Command']
  }
  'POST /devices/{device_id}/services/{service_id}': {
    query: never
    body: Schemas['ServiceInvocation']
    response: Schemas['Command']
  }
  'GET /devices/{device_id}/commands': {
    query: { limit?: number; cursor?: string; waiting?: boolean }
    body: never
    response: Schemas['CommandList']
  }
  'DELETE /devices/{device_id}/commands/{command_id}': {
    query: never
    body: never
    response: void
  }
  'GET /alarms': {
    query: { limit?: number; cursor?: string; active?: boolean; acknowledged?: boolean; severity?: 'info' | 'warning' | 'critical'; device_id?: Schemas['Id']; product_id?: Schemas['Id']; category?: string }
    body: never
    response: Schemas['AlarmList']
  }
  'POST /alarms/{alarm_id}/acknowledge': {
    query: never
    body: never
    response: Schemas['Alarm']
  }
  'GET /alarm-rules': {
    query: { limit?: number; cursor?: string; product_id?: Schemas['Id']; device_id?: Schemas['Id']; category?: string }
    body: never
    response: Schemas['AlarmRuleList']
  }
  'POST /alarm-rules': {
    query: never
    body: Schemas['NewAlarmRule']
    response: Schemas['AlarmRule']
  }
  'PATCH /alarm-rules/{rule_id}': {
    query: never
    body: Schemas['AlarmRuleUpdate']
    response: Schemas['AlarmRule']
  }
  'DELETE /alarm-rules/{rule_id}': {
    query: never
    body: never
    response: void
  }
  'GET /products/{product_id}/display': {
    query: never
    body: never
    response: Schemas['ProductDisplaySettings']
  }
  'PUT /products/{product_id}/display': {
    query: never
    body: Schemas['ProductDisplaySettings']
    response: Schemas['ProductDisplaySettings']
  }
  'POST /devices/{device_id}/claim-code': {
    query: never
    body: Schemas['ClaimCodeRequest']
    response: Schemas['ClaimCode']
  }
  'DELETE /devices/{device_id}/claim-code': {
    query: never
    body: never
    response: void
  }
  'POST /claim-codes': {
    query: never
    body: Schemas['ClaimCodeBatch']
    response: Schemas['ClaimCodeList']
  }
  'GET /groups': {
    query: { limit?: number; cursor?: string; parent_id?: Schemas['Id'] }
    body: never
    response: Schemas['GroupList']
  }
  'POST /groups': {
    query: never
    body: Schemas['NewGroup']
    response: Schemas['GroupDetail']
  }
  'GET /group-tree': {
    query: { category?: string; limit?: number; cursor?: string }
    body: never
    response: Schemas['GroupTree']
  }
  'GET /groups/{group_id}': {
    query: never
    body: never
    response: Schemas['GroupDetail']
  }
  'PATCH /groups/{group_id}': {
    query: never
    body: Schemas['GroupUpdate']
    response: Schemas['GroupDetail']
  }
  'DELETE /groups/{group_id}': {
    query: never
    body: never
    response: void
  }
  'POST /groups/{group_id}/devices': {
    query: never
    body: Schemas['GroupAssignment']
    response: void
  }
  'GET /overview': {
    query: never
    body: never
    response: Schemas['Overview']
  }
  'GET /audit-logs': {
    query: { limit?: number; cursor?: string; actor_type?: 'admin' | 'user' | 'system'; actor_id?: Schemas['Id']; action?: string; target_type?: string; target_id?: string; outcome?: 'success' | 'failure'; from?: string; to?: string }
    body: never
    response: Schemas['AuditList']
  }
  'GET /app-users': {
    query: { limit?: number; cursor?: string; status?: 'active' | 'disabled' }
    body: never
    response: Schemas['AppUserList']
  }
  'POST /app-users/lookup': {
    query: never
    body: Schemas['AppUserLookup']
    response: Schemas['AppUserList']
  }
  'GET /app-users/{user_id}': {
    query: never
    body: never
    response: Schemas['AppUser']
  }
  'PATCH /app-users/{user_id}': {
    query: never
    body: Schemas['AppUserUpdate']
    response: Schemas['AppUser']
  }
  'POST /app-users/{user_id}/erase': {
    query: never
    body: Schemas['AppUserErasure']
    response: void
  }
  'GET /app-users/{user_id}/devices': {
    query: { limit?: number; cursor?: string }
    body: never
    response: Schemas['AppUserDeviceList']
  }
  'GET /conversations': {
    query: { limit?: number; cursor?: string; device_id?: Schemas['Id']; user_id?: Schemas['Id'] }
    body: never
    response: Schemas['ConversationList']
  }
  'GET /conversations/{session_id}': {
    query: never
    body: never
    response: Schemas['Conversation']
  }
  'GET /conversations/{session_id}/messages': {
    query: { limit?: number; cursor?: string }
    body: never
    response: Schemas['TranscriptList']
  }
  'GET /brands': {
    query: { limit?: number; cursor?: string }
    body: never
    response: Schemas['BrandSettingsList']
  }
  'GET /brands/{brand_id}': {
    query: never
    body: never
    response: Schemas['BrandSettings']
  }
  'PATCH /brands/{brand_id}': {
    query: never
    body: Schemas['BrandUpdate']
    response: Schemas['BrandSettings']
  }
  'GET /provider-credentials': {
    query: { limit?: number; cursor?: string; kind?: 'asr' | 'llm' | 'tts' | 'vision' | 'speaker' | 'sms' | 'email' | 'push' }
    body: never
    response: Schemas['CredentialList']
  }
  'POST /provider-credentials': {
    query: never
    body: Schemas['NewCredential']
    response: Schemas['Credential']
  }
  'PATCH /provider-credentials/{credential_id}': {
    query: never
    body: Schemas['CredentialUpdate']
    response: Schemas['Credential']
  }
  'DELETE /provider-credentials/{credential_id}': {
    query: never
    body: never
    response: void
  }
  'GET /agent-templates': {
    query: { limit?: number; cursor?: string }
    body: never
    response: Schemas['AgentTemplateList']
  }
  'POST /agent-templates': {
    query: never
    body: Schemas['NewAgentTemplate']
    response: Schemas['AgentTemplate']
  }
  'GET /agent-templates/{agent_id}': {
    query: never
    body: never
    response: Schemas['AgentTemplate']
  }
  'PATCH /agent-templates/{agent_id}': {
    query: never
    body: Schemas['AgentTemplateUpdate']
    response: Schemas['AgentTemplate']
  }
  'DELETE /agent-templates/{agent_id}': {
    query: never
    body: never
    response: void
  }
  'GET /voices': {
    query: { limit?: number; cursor?: string; language?: string }
    body: never
    response: Schemas['PresetVoiceList']
  }
  'GET /usage': {
    query: { from?: string; to?: string }
    body: never
    response: Schemas['Usage']
  }
  'GET /services/catalog': {
    query: never
    body: never
    response: Schemas['ServiceCatalog']
  }
  'GET /services': {
    query: never
    body: never
    response: Schemas['ServiceOverview']
  }
  'POST /services/try': {
    query: never
    body: Schemas['ServiceTry']
    response: Schemas['ServiceTryResult']
  }
  'POST /provider-credentials/test': {
    query: never
    body: Schemas['ServiceTest']
    response: Schemas['ServiceTestResult']
  }
  'GET /platform/services': {
    query: never
    body: never
    response: Schemas['ServiceOverview']
  }
  'GET /platform/system': {
    query: never
    body: never
    response: Schemas['SystemStatus']
  }
  'GET /platform/provider-credentials': {
    query: { limit?: number; cursor?: string; kind?: 'asr' | 'llm' | 'tts' | 'vision' | 'speaker' | 'sms' | 'email' | 'push' }
    body: never
    response: Schemas['CredentialList']
  }
  'POST /platform/provider-credentials': {
    query: never
    body: Schemas['NewCredential']
    response: Schemas['Credential']
  }
  'POST /platform/provider-credentials/test': {
    query: never
    body: Schemas['ServiceTest']
    response: Schemas['ServiceTestResult']
  }
  'PATCH /platform/provider-credentials/{credential_id}': {
    query: never
    body: Schemas['CredentialUpdate']
    response: Schemas['Credential']
  }
  'DELETE /platform/provider-credentials/{credential_id}': {
    query: never
    body: never
    response: void
  }
  'GET /provider-credentials/{credential_id}/voice-slots': {
    query: never
    body: never
    response: Schemas['VoiceSlots']
  }
  'PUT /provider-credentials/{credential_id}/voice-slots': {
    query: never
    body: Schemas['VoiceSlotList']
    response: Schemas['VoiceSlots']
  }
  'GET /platform/provider-credentials/{credential_id}/voice-slots': {
    query: never
    body: never
    response: Schemas['VoiceSlots']
  }
  'PUT /platform/provider-credentials/{credential_id}/voice-slots': {
    query: never
    body: Schemas['VoiceSlotList']
    response: Schemas['VoiceSlots']
  }
  'GET /products/{product_id}/wake-words': {
    query: never
    body: never
    response: Schemas['WakeWordList']
  }
  'POST /products/{product_id}/wake-words': {
    query: never
    body: Schemas['NewWakeWord']
    response: Schemas['WakeWord']
  }
  'PATCH /wake-words/{wake_word_id}': {
    query: never
    body: Schemas['WakeWordUpdate']
    response: Schemas['WakeWord']
  }
  'POST /wake-words/{wake_word_id}/models': {
    query: never
    body: Schemas['NewWakeModel']
    response: Schemas['WakeModel']
  }
  'PUT /wake-models/{model_id}/file': {
    query: never
    body: { file: string }
    response: Schemas['WakeModel']
  }
  'PATCH /wake-models/{model_id}': {
    query: never
    body: Schemas['WakeModelUpdate']
    response: Schemas['WakeModel']
  }
  'GET /products/{product_id}/wake-settings': {
    query: never
    body: never
    response: Schemas['WakeSettings']
  }
  'PUT /products/{product_id}/wake-settings': {
    query: never
    body: Schemas['WakeSettings']
    response: Schemas['WakeSettings']
  }
  'GET /products/{product_id}/wake-statistics': {
    query: { from?: string; to?: string }
    body: never
    response: Schemas['WakeStatistics']
  }
  'GET /products/{product_id}/wake-recordings': {
    query: never
    body: never
    response: Schemas['WakeRecordingCounts']
  }
  'GET /products/{product_id}/wake-samples': {
    query: { limit?: number; cursor?: string }
    body: never
    response: Schemas['WakeSampleList']
  }
  'GET /wake-samples/{sample_id}': {
    query: never
    body: never
    response: Schemas['WakeSample']
  }
  'POST /devices/{device_id}/wake-model': {
    query: never
    body: Schemas['WakeDelivery']
    response: Schemas['Command']
  }
  'GET /firmware': {
    query: { limit?: number; cursor?: string; product_id?: string; status?: 'draft' | 'released' | 'withdrawn' }
    body: never
    response: Schemas['FirmwareList']
  }
  'POST /firmware': {
    query: never
    body: Schemas['FirmwareUpload']
    response: Schemas['Firmware']
  }
  'GET /firmware/{firmware_id}': {
    query: never
    body: never
    response: Schemas['Firmware']
  }
  'PATCH /firmware/{firmware_id}': {
    query: never
    body: Schemas['FirmwareUpdate']
    response: Schemas['Firmware']
  }
  'DELETE /firmware/{firmware_id}': {
    query: never
    body: never
    response: void
  }
  'POST /firmware/{firmware_id}/release': {
    query: never
    body: never
    response: Schemas['Firmware']
  }
  'POST /firmware/{firmware_id}/withdraw': {
    query: never
    body: never
    response: Schemas['Firmware']
  }
  'GET /firmware-limits': {
    query: never
    body: never
    response: Schemas['FirmwareLimits']
  }
  'GET /firmware-versions': {
    query: { product_id?: string }
    body: never
    response: Schemas['FirmwareVersionList']
  }
  'GET /firmware-campaigns': {
    query: { limit?: number; cursor?: string }
    body: never
    response: Schemas['FirmwareCampaignList']
  }
  'POST /firmware-campaigns': {
    query: never
    body: Schemas['NewFirmwareCampaign']
    response: Schemas['FirmwareCampaign']
  }
  'GET /firmware-campaigns/{campaign_id}': {
    query: never
    body: never
    response: Schemas['FirmwareCampaign']
  }
  'PATCH /firmware-campaigns/{campaign_id}': {
    query: never
    body: Schemas['FirmwareCampaignUpdate']
    response: Schemas['FirmwareCampaign']
  }
  'POST /firmware-campaigns/{campaign_id}/start': {
    query: never
    body: never
    response: Schemas['FirmwareCampaign']
  }
  'POST /firmware-campaigns/{campaign_id}/pause': {
    query: never
    body: never
    response: Schemas['FirmwareCampaign']
  }
  'POST /firmware-campaigns/{campaign_id}/resume': {
    query: never
    body: never
    response: Schemas['FirmwareCampaign']
  }
  'POST /firmware-campaigns/{campaign_id}/end': {
    query: never
    body: never
    response: Schemas['FirmwareCampaign']
  }
  'GET /firmware-campaigns/{campaign_id}/devices': {
    query: { limit?: number; cursor?: string; status?: Schemas['FirmwareUpgradeState'] }
    body: never
    response: Schemas['FirmwareUpgradeList']
  }
  'GET /devices/{device_id}/firmware': {
    query: never
    body: never
    response: Schemas['DeviceFirmwareState']
  }
  'POST /devices/{device_id}/firmware/upgrade': {
    query: never
    body: Schemas['FirmwareUpgradeRequest']
    response: Schemas['FirmwareUpgrade']
  }
  'POST /devices/{device_id}/firmware/cancel': {
    query: never
    body: never
    response: void
  }
}

export const errorCodes = [
  'request.malformed',
  'request.validation_failed',
  'request.rate_limited',
  'request.idempotency_conflict',
  'request.unknown_route',
  'request.method_not_allowed',
  'server.internal',
  'server.unavailable',
  'auth.token_invalid',
  'auth.token_expired',
  'auth.refresh_token_invalid',
  'auth.account_disabled',
  'auth.invalid_credentials',
  'auth.too_many_attempts',
  'admin.permission_denied',
  'admin.tenant_required',
  'admin.tenant_header_not_allowed',
  'tenant.suspended',
  'tenant.not_found',
  'tenant.already_exists',
  'account.not_found',
  'account.username_taken',
  'account.email_taken',
  'account.role_not_allowed',
  'account.self_change_not_allowed',
  'account.last_platform_admin',
  'category.not_found',
  'category.key_taken',
  'category.in_use',
  'category.limit_reached',
  'product.not_found',
  'product.key_taken',
  'product.not_preregistered',
  'device.not_found',
  'device.already_exists',
  'device.bound',
  'device.has_devices_behind',
  'device.disabled',
  'device.nested_parent',
  'device.has_children',
  'device.address_taken',
  'device.protocol_mismatch',
  'device.not_behind_gateway',
  'device.already_bound',
  'device.behind_gateway',
  'device.watch_limit',
  'device.service_not_found',
  'group.not_found',
  'group.not_empty',
  'group.cycle',
  'group.too_deep',
  'alarm.not_found',
  'alarm_rule.not_found',
  'command.not_found',
  'command.not_cancellable',
  'app_user.not_found',
  'chat.session_not_found',
  'brand.not_found',
  'brand.content_rejected',
  'credential.not_found',
  'credential.name_taken',
  'credential.no_voice_slots',
  'credential.voice_slot_taken',
  'agent.not_found',
  'agent.content_rejected',
  'agent.voice_unavailable',
  'wake_word.not_found',
  'wake_word.exists',
  'wake_word.unsupported',
  'wake_model.not_found',
  'wake_model.exists',
  'wake_model.wrong_state',
  'wake_model.no_file',
  'wake_model.in_use',
  'wake_model.not_deliverable',
  'wake_recording.not_found',
  'upload.too_large',
  'firmware.not_found',
  'firmware.campaign_not_found',
  'firmware.already_exists',
  'firmware.too_large',
  'firmware.wrong_status',
  'firmware.unsupported',
  'firmware.behind_gateway',
  'firmware.not_newer',
  'firmware.wrong_device',
  'firmware.nothing_to_upgrade',
  'firmware.upgrade_in_progress',
  'firmware.unavailable',
] as const
