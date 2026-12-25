// Shapes of the admin API, modelled on docs/domain-model.md and section 13 of
// docs/plan-phase1.md. JSON names are snake_case, times are RFC 3339 in UTC.
// Fields marked "gap" are not in the domain model yet.

export type Id = string

export type Role = 'platform_admin' | 'tenant_admin' | 'operator' | 'viewer'

export interface AdminUser {
  id: Id
  tenant_id: Id | null
  username: string
  email: string
  role: Role
}

export interface Tenant {
  id: Id
  name: string
  slug: string
  status: 'active' | 'suspended'
  timezone: string
  default_locale: string
}

export interface Brand {
  name: string
  logo_url: string | null
  primary_color: string
  secondary_color: string
}

export interface Session {
  user: AdminUser
}

/** What the current tenant has, which decides what the menu shows. */
export interface TenantContext {
  tenant: Tenant
  brand: Brand
  capabilities: Capability[]
  provisioning: ProvisioningMode[]
}

/** `gateway` and `learning` are gaps: the domain model lists only the first four. */
export type Capability = 'voice' | 'ota' | 'mcp' | 'telemetry' | 'gateway' | 'learning'

export type ProvisioningMode = 'activation_code' | 'pre_registered'

export type ValueType = 'bool' | 'int' | 'float' | 'string' | 'enum' | 'json'

export interface ThingProperty {
  id: string
  name: string
  type: ValueType
  access: 'r' | 'rw'
  unit?: string
  min?: number
  max?: number
  step?: number
  options?: string[]
}

export interface ThingEvent {
  id: string
  name: string
}

export interface ThingService {
  id: string
  name: string
  source?: 'mcp' | 'model'
  input_schema?: Record<string, unknown>
}

export interface ThingModel {
  properties: ThingProperty[]
  events: ThingEvent[]
  services: ThingService[]
}

export interface Point {
  id: string
  property_id: string
  name: string
  function_code: number
  address: number
  data_type: 'int16' | 'uint16' | 'int32' | 'uint32' | 'float32' | 'bit'
  byte_order: 'ABCD' | 'CDAB' | 'BADC' | 'DCBA'
  scale: number
  offset: number
  unit: string
  access: 'r' | 'rw'
}

export interface PointGroup {
  id: string
  name: string
  period_seconds: number
  report: 'periodic' | 'on_change'
  points: Point[]
}

export interface LinkSettings {
  access: 'mqtt_report' | 'tcp_transparent'
  baud_rate: number
  data_format: string
  timeout_ms: number
  retries: number
  heartbeat_seconds: number
}

/** Interpreted and validated by the protocol adapter. */
export type ProtocolConfig =
  | { kind: 'link'; version: number; link: LinkSettings }
  | { kind: 'point_table'; version: number; groups: PointGroup[] }

export interface Product {
  id: Id
  key: string
  name: string
  /** A registry key, not a closed enum: the console falls back to `generic`. */
  category: string
  protocol: string
  capabilities: Capability[]
  provisioning: ProvisioningMode
  require_proof: boolean
  thing_model: ThingModel
  protocol_config: ProtocolConfig | null
  default_agent_id: Id | null
  board_types: string[]
  status: 'active' | 'disabled'
  check_in_url: string
  /** Gap: how many devices the product has, to save one query per row. */
  device_count: number
  created_at: string
}

export interface DeviceGroup {
  id: Id
  parent_id: Id | null
  name: string
  device_count: number
}

export type DeviceStatus = 'inactive' | 'active' | 'disabled'

export interface Device {
  id: Id
  product_id: Id
  device_key: string
  serial_number: string
  name: string
  status: DeviceStatus
  online: boolean
  /** Sub-devices only: does it answer on its gateway's bus. */
  answering: boolean | null
  last_seen_at: string | null
  firmware_version: string
  board_type: string
  ip: string
  activated_at: string | null
  agent_id: Id | null
  language: string
  parent_id: Id | null
  /** Address on the parent's bus, for example a Modbus unit number. */
  address: string
  group_id: Id | null
  /** Masked phone of the owner, for devices bound by an app user. */
  owner_label: string
  child_count: number
}

export interface DeviceQuery {
  search?: string
  product_id?: Id
  status?: DeviceStatus
  online?: boolean
  group_id?: Id
  parent_id?: Id
  include_sub_devices?: boolean
  limit: number
  cursor?: string
}

export interface Page<T> {
  items: T[]
  next_cursor: string
  /** Gap: cursor paging has no total; the list shows it when present. */
  total?: number
}

export type Quality = 'good' | 'uncertain' | 'bad'

export interface PropertyReport {
  property_id: string
  value: number | string | boolean | null
  quality: Quality
  device_time: string
  received_at: string
  /** Sent late, after the link came back. */
  backfill: boolean
}

export interface HistorySample {
  time: string
  value: number | null
  quality: Quality
}

export type CommandState = 'queued' | 'sent' | 'succeeded' | 'failed' | 'expired'

export interface PendingCommand {
  id: Id
  device_id: Id
  kind: 'set_property' | 'invoke_service'
  target: string
  argument: string
  state: CommandState
  created_at: string
  expires_at: string
  error?: string
}

export interface ChatSession {
  id: Id
  device_id: Id
  agent_name: string
  started_at: string
  turn_count: number
  summary: string
}

export interface ChatMessage {
  id: Id
  role: 'user' | 'assistant' | 'tool'
  text: string
  tool_name?: string
  created_at: string
}

export interface LearningItem {
  id: Id
  device_id: Id
  title: string
  category: string
  description: string
  foreign_word: string
  /** Fake data has no photos; the card shows a placeholder tinted by this. */
  hue: number
  created_at: string
}

export interface Firmware {
  id: Id
  product_id: Id
  version: string
  size: number
  release_notes: string
  released_at: string
}

export type UpgradeState = 'none' | 'pending' | 'downloading' | 'succeeded' | 'failed'

export interface UpgradeStatus {
  current_version: string
  available: Firmware | null
  state: UpgradeState
  history: { id: Id; from_version: string; to_version: string; state: UpgradeState; time: string }[]
}

export interface DeviceEvent {
  id: Id
  time: string
  type: 'online' | 'offline' | 'event' | 'command' | 'property' | 'message' | 'alarm'
  device_id: Id
  device_name: string
  detail: string
}

export interface Alarm {
  id: Id
  device_id: Id
  device_name: string
  title: string
  level: 'critical' | 'warning'
  started_at: string
  acknowledged: boolean
}

export interface Overview {
  by_category: { category: string; total: number; online: number }[]
  conversations_today: number
  open_alarms: Alarm[]
  trend: { day: string; conversations: number; photos: number }[]
  recent_events: DeviceEvent[]
}

export interface Voice {
  id: Id
  name: string
  gender: 'female' | 'male' | 'child' | 'neutral'
  language: string
}

export interface LlmProfile {
  id: Id
  name: string
}

export interface Agent {
  id: Id
  name: string
  avatar_url: string
  description: string
  persona_prompt: string
  greeting: string
  /** Empty: follow the language the device reports. */
  language: string
  voice_id: Id
  llm_profile_id: Id
  memory_enabled: boolean
  is_template: boolean
  /** Gap: names of the products that use it by default. */
  default_for: string[]
}

export type AgentInput = Omit<Agent, 'id' | 'is_template' | 'default_for'>

export interface NewDevice {
  product_id: Id
  serial_number: string
  name: string
  group_id: Id | null
}

export interface ImportResult {
  created: number
  errors: { line: number; code: ImportError; serial: string }[]
}

export type ImportError = 'device.serial_required' | 'device.serial_taken' | 'device.serial_invalid'
