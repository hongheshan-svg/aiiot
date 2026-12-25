// Generated from api/openapi/admin-v1.yaml by tool/gen-api.mjs. Do not edit;
// run `pnpm gen:api` after the contract changes.

export type Schemas = {
  Id: string
  Problem: { type: string; title: string; status: number; detail?: string | null; code: Schemas['ErrorCode']; request_id?: string | null; errors?: Array<Schemas['FieldError']> }
  FieldError: { field: string; code: string; message?: string | null; detail?: string }
  ErrorCode: 'request.malformed' | 'request.validation_failed' | 'request.rate_limited' | 'request.idempotency_conflict' | 'request.unknown_route' | 'request.method_not_allowed' | 'server.internal' | 'server.unavailable' | 'auth.token_invalid' | 'auth.token_expired' | 'auth.refresh_token_invalid' | 'auth.account_disabled' | 'auth.invalid_credentials' | 'auth.too_many_attempts' | 'admin.permission_denied' | 'admin.tenant_required' | 'admin.tenant_header_not_allowed' | 'tenant.suspended' | 'tenant.not_found' | 'tenant.already_exists' | 'account.not_found' | 'account.username_taken' | 'account.email_taken' | 'account.role_not_allowed' | 'account.self_change_not_allowed' | 'account.last_platform_admin' | 'product.not_found' | 'product.key_taken' | 'product.not_preregistered' | 'device.not_found' | 'device.already_exists' | 'device.disabled' | 'device.nested_parent' | 'device.has_children' | 'device.address_taken' | 'device.protocol_mismatch' | 'device.not_behind_gateway' | 'device.service_not_found' | 'group.not_found' | 'group.not_empty' | 'group.cycle' | 'group.too_deep' | 'alarm.not_found' | 'alarm_rule.not_found' | 'command.not_found' | 'command.not_cancellable'
  Role: 'platform_admin' | 'tenant_admin' | 'operator' | 'viewer'
  Password: string
  Username: string
  LoginRequest: { username: string; password: string }
  RefreshRequest: { refresh_token: string }
  TokenPair: { access_token: string; refresh_token: string; expires_in: number; account: Schemas['Account'] }
  Account: { id: Schemas['Id']; tenant_id?: Schemas['Id'] | null; username: Schemas['Username']; email?: string | null; role: Schemas['Role']; status: 'active' | 'disabled'; locale?: string | null; last_login_at?: string | null; created_at: string }
  NewAccount: { username: Schemas['Username']; password: Schemas['Password']; role: Schemas['Role']; email?: string }
  AccountUpdate: { role?: Schemas['Role']; status?: 'active' | 'disabled' }
  AccountList: { items: Array<Schemas['Account']>; next_cursor: string }
  ProfileUpdate: { locale?: string }
  PasswordChange: { old_password: string; new_password: Schemas['Password'] }
  PasswordReset: { password: Schemas['Password'] }
  Tenant: { id: Schemas['Id']; name: string; slug: string; status: 'active' | 'suspended'; timezone: string; default_locale: string; created_at: string }
  TenantList: { items: Array<Schemas['Tenant']>; next_cursor: string }
  NewTenant: { name: string; slug: string; brand_name?: string; app_key?: string; timezone?: string; locale?: string }
  TenantUpdate: { status: 'active' | 'suspended' }
  Context: { account: Schemas['Account']; permissions: Array<string>; tenant?: Schemas['TenantContext'] | null; categories: Array<Schemas['Category']>; provisioning_modes: Array<string> }
  TenantContext: { id: Schemas['Id']; name: string; slug: string; status: 'active' | 'suspended'; timezone: string; default_locale: string; created_at: string; brands: Array<Schemas['Brand']> }
  Brand: { id: Schemas['Id']; name: string; app_key: string }
  Category: { name: string; protocol?: string | null; capabilities: Array<string>; provisioning: string }
  ThingModel: { properties: Array<Schemas['Property']>; events: Array<Schemas['Event']>; services: Array<Schemas['Service']> }
  Property: { id: string; name?: string; type: 'bool' | 'int' | 'float' | 'string' | 'enum' | 'json'; access: 'r' | 'rw'; min?: number; max?: number; step?: number; unit?: string; options?: Array<Schemas['Option']> }
  Option: { value: string; name?: string }
  Event: { id: string; name?: string; params?: unknown }
  Service: { id: string; name?: string; source?: string; description?: string; input_schema?: Record<string, unknown> }
  ThingModelInput: Record<string, unknown>
  PropertyHint: { list?: boolean; key?: boolean; widget?: '' | 'number' | 'gauge' | 'switch' | 'state' }
  Presentation: Record<string, Schemas['PropertyHint']>
  Catalog: { categories: Array<Schemas['Kind']>; protocols: Array<Schemas['Protocol']>; capabilities: Array<Schemas['CapabilityEntry']>; provisioning_modes: Array<string> }
  Kind: { key: string; name?: string; protocol: string | null; capabilities: Array<string>; provisioning: string; thing_model: Schemas['ThingModel'] }
  Protocol: { key: string; name?: string; checks_config: boolean; checks_thing_model: boolean; checks_addresses: boolean; fixed_key_format: boolean; describes_connection: boolean }
  CapabilityEntry: { key: string; name?: string }
  ConnectionInfo: { name: string; value: string }
  Product: { id: Schemas['Id']; key: string; name: string; category: string; protocol: string; capabilities: Array<string>; provisioning: string; status: 'active' | 'disabled'; require_proof: boolean; allow_plaintext_control: boolean; is_default: boolean; board_types: Array<string>; thing_model: Schemas['ThingModel']; protocol_config: Record<string, unknown>; presentation: Schemas['Presentation']; device_count: number; connection?: Array<Schemas['ConnectionInfo']>; created_at: string; updated_at: string }
  ProductList: { items: Array<Schemas['Product']>; next_cursor: string }
  NewProduct: { name: string; category: string; key?: string; protocol?: string; capabilities?: Array<string>; provisioning?: string; board_types?: Array<string>; thing_model?: Schemas['ThingModelInput']; protocol_config?: Record<string, unknown>; presentation?: Schemas['Presentation']; require_proof?: boolean; allow_plaintext_control?: boolean; is_default?: boolean }
  ProductUpdate: { name?: string; status?: 'active' | 'disabled'; require_proof?: boolean; allow_plaintext_control?: boolean; is_default?: boolean; board_types?: Array<string>; thing_model?: Schemas['ThingModelInput']; protocol_config?: Record<string, unknown>; presentation?: Schemas['Presentation'] }
  Device: { id: Schemas['Id']; product_id: Schemas['Id']; product_key: string; product_name: string; category: string; device_key: string; serial_number: string; name: string; status: 'inactive' | 'active' | 'disabled'; online: boolean; last_seen_at: string | null; firmware_version: string; board_type: string; ip: string; language: string; activated_at: string | null; group_id: Schemas['Id'] | null; parent_id: Schemas['Id'] | null; address: string; child_count: number; link_encrypted: boolean | null; active_alarms: number; alarm_severity: 'info' | 'warning' | 'critical' | null; values: Array<Schemas['Value']>; created_at: string }
  DeviceDetail: { id: Schemas['Id']; product_id: Schemas['Id']; product_key: string; product_name: string; category: string; device_key: string; serial_number: string; name: string; status: 'inactive' | 'active' | 'disabled'; online: boolean; last_seen_at: string | null; firmware_version: string; board_type: string; ip: string; language: string; activated_at: string | null; group_id: Schemas['Id'] | null; parent_id: Schemas['Id'] | null; address: string; child_count: number; link_encrypted: boolean | null; active_alarms: number; alarm_severity: 'info' | 'warning' | 'critical' | null; values: Array<Schemas['Value']>; created_at: string; parent: Schemas['DeviceRef'] | null; protocol_config: Record<string, unknown> }
  DeviceRef: { id: Schemas['Id']; name: string; device_key: string; online: boolean }
  DeviceList: { items: Array<Schemas['Device']>; next_cursor: string; total: number }
  NewDevice: { product_id: Schemas['Id']; device_key: string; serial_number?: string; name?: string; group_id?: Schemas['Id']; parent_id?: Schemas['Id']; address?: string; protocol_config?: Record<string, unknown> }
  DeviceUpdate: { name?: string; status?: 'active' | 'disabled'; group_id?: string; protocol_config?: Record<string, unknown> }
  DeviceMove: { parent_id: string; address: string }
  Value: { property: string; value: unknown; at: string; quality: string }
  LatestValues: { items: Array<Schemas['Value']> }
  Point: { at: string; value: unknown; quality: string }
  History: { property: string; from: string; to: string; points: Array<Schemas['Point']>; truncated: boolean }
  Bucket: { start: string; count: number; bad: number; min: number | null; max: number | null; avg: number | null; first: number | null; last: number | null }
  Buckets: { property: string; from: string; to: string; width_seconds: number; buckets: Array<Schemas['Bucket']> }
  PropertyWrite: { values: Record<string, unknown>; ttl_seconds?: number; wait_seconds?: number }
  ServiceInvocation: { arguments?: Record<string, unknown>; ttl_seconds?: number; wait_seconds?: number }
  Command: { id: Schemas['Id']; device_id: Schemas['Id']; kind: 'property_set' | 'service'; service?: string; arguments: Record<string, unknown>; outcome: 'applied' | 'mismatch' | 'queued' | 'refused' | 'unknown' | 'expired' | 'cancelled'; error_code?: string; error?: string; result?: unknown; created_at: string; expires_at: string; sent_at?: string | null; finished_at?: string | null; created_by?: string }
  CommandList: { items: Array<Schemas['Command']>; next_cursor: string }
  Alarm: { id: Schemas['Id']; rule_id: Schemas['Id'] | null; device_id: Schemas['Id']; device_name: string; device_key: string; product_id: Schemas['Id']; category: string; property: string; property_name: string; unit: string; severity: 'info' | 'warning' | 'critical'; active: boolean; value: number; count: number; first_at: string; last_at: string; cleared_at: string | null; acknowledged_at: string | null; acknowledged_by: string }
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
  'GET /devices': {
    query: { limit?: number; cursor?: string; product_id?: Schemas['Id']; category?: string; status?: 'inactive' | 'active' | 'disabled'; online?: boolean; parent_id?: Schemas['Id']; behind_gateway?: boolean; group_id?: Schemas['Id']; q?: string; sort?: 'created' | 'name' | 'address' | 'last_seen'; order?: 'asc' | 'desc' }
    body: never
    response: Schemas['DeviceList']
  }
  'POST /devices': {
    query: never
    body: Schemas['NewDevice']
    response: Schemas['DeviceDetail']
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
    query: { limit?: number; cursor?: string; active?: boolean; acknowledged?: boolean; severity?: 'info' | 'warning' | 'critical'; device_id?: Schemas['Id']; product_id?: Schemas['Id'] }
    body: never
    response: Schemas['AlarmList']
  }
  'POST /alarms/{alarm_id}/acknowledge': {
    query: never
    body: never
    response: Schemas['Alarm']
  }
  'GET /alarm-rules': {
    query: { limit?: number; cursor?: string; product_id?: Schemas['Id']; device_id?: Schemas['Id'] }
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
  'product.not_found',
  'product.key_taken',
  'product.not_preregistered',
  'device.not_found',
  'device.already_exists',
  'device.disabled',
  'device.nested_parent',
  'device.has_children',
  'device.address_taken',
  'device.protocol_mismatch',
  'device.not_behind_gateway',
  'device.service_not_found',
  'group.not_found',
  'group.not_empty',
  'group.cycle',
  'group.too_deep',
  'alarm.not_found',
  'alarm_rule.not_found',
  'command.not_found',
  'command.not_cancellable',
] as const
