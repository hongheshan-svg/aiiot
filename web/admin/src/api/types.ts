import type { Schemas } from './http/contract'

// The console's own shapes. What the admin API sends is generated from its
// contract into `http/contract.ts` and mapped onto these in `http/map.ts`. They
// also cover what only the fake backend offers so far; JSON names are
// snake_case, times are RFC 3339 in UTC.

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
  /** Permission codes of the signed-in role; what is not here is not offered. */
  permissions: string[]
  /** This account may say where an outside service is called. */
  may_set_vendor_address?: boolean
  /** Gap: the kinds of hardware the tenant has products of. */
  categories: CategoryInfo[]
}

export type Tone = 'blue' | 'orange' | 'green' | 'purple' | 'yellow' | 'slate'

/**
 * A kind of hardware, as the server knows it. A console module for it, if there
 * is one, overrides the name, icon and colour.
 */
export interface CategoryInfo {
  key: string
  name: string
  icon: string
  tone: Tone
  capabilities: Capability[]
  provisioning: ProvisioningMode[]
}

/** `gateway`, `learning` and `camera` are gaps: the domain model lists only the first four. */
export type Capability = 'voice' | 'ota' | 'mcp' | 'telemetry' | 'gateway' | 'learning' | 'camera'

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
  options?: ThingOption[]
  /** For a device that offers tools: where the value is read and how it is set. */
  read?: { service: string; path?: string }
  write?: { service: string; argument: string }
}

export interface ThingOption {
  value: string
  name?: string
}

export interface ThingEvent {
  id: string
  name: string
}

export interface ThingService {
  id: string
  name: string
  source?: 'mcp' | 'model'
  description?: string
  input_schema?: Record<string, unknown>
  /** Kept from end users and from a model that acts for them. */
  hidden?: boolean
  /** Kept from language models: a person has to ask for it. */
  user_only?: boolean
}

/** A service of one device: what its product declares and what it reported. */
export interface DeviceService extends ThingService {
  origin: 'declared' | 'discovered' | 'both'
}

/** Why the last change of a property was given up. */
export interface ValueFailure {
  code: string
  at: string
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
  /** What the API stores: the adapter alone knows its shape. */
  | { kind: 'raw'; value: Record<string, unknown> }

export type Widget = 'number' | 'gauge' | 'switch' | 'state'

/**
 * Gap: how the console shows a property. A setting of the product, kept apart
 * from the thing model, which describes the hardware only.
 */
export interface PropertyHint {
  /** Shown on the device header and the dashboard. */
  key?: boolean
  /** A column of the device list. */
  list?: boolean
  widget?: Widget
  /** How the dashboard adds up a numeric property over devices. */
  aggregate?: 'sum' | 'avg'
}

export type Presentation = Record<string, PropertyHint>

export interface NewProduct {
  name: string
  category: string
  /** Set when the category is new: it gets the generic console. */
  new_category: { name: string; icon: string; tone: Tone } | null
  protocol: string
  capabilities: Capability[]
  provisioning: ProvisioningMode
  /** Left out: the server gives the product the category's defaults. */
  thing_model?: ThingModel
  presentation: Presentation
}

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
  /** Writes and service calls also go out over unencrypted connections. */
  allow_plaintext_control: boolean
  /** What to set in the devices, when the adapter says. */
  connection?: { name: string; value: string }[]
  thing_model: ThingModel
  presentation: Presentation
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
  kind?: string
  child_count?: number
  device_count: number
  /** In the group and all within it. */
  subtree_device_count?: number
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
  /** Of the current connection, for a sub-device its gateway's; null while offline or unknown. */
  link_encrypted: boolean | null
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
  /** How many of the devices behind it are online. */
  children_online?: number
  /** An app user is bound to it. */
  bound?: boolean
  /** Of one device read on its own: what became of its latest claim code. */
  claim_code?: ClaimState | null
  /** Of one device read on its own: its services and when it last listed its tools. */
  services?: DeviceService[]
  tools_discovered_at?: string | null
}

export interface DeviceQuery {
  search?: string
  product_id?: Id
  status?: DeviceStatus
  online?: boolean
  group_id?: Id
  parent_id?: Id
  include_sub_devices?: boolean
  behind_gateway?: boolean
  /** Gap: the kinds of hardware to list, one product line. */
  categories?: string[]
  /** Gap: the filters and orders the product lines need. */
  agent_id?: Id
  bound?: boolean
  low_battery?: boolean
  firmware?: string
  alarm?: 'any' | 'info' | 'warning' | 'critical' | 'unacknowledged' | 'none'
  silent?: boolean
  /** Behind a gateway that is online: whether it is there on the bus. */
  answering?: boolean
  include_subgroups?: boolean
  ungrouped?: boolean
  sort?: DeviceSort
  limit: number
  cursor?: string
}

export type DeviceSort = 'name' | 'last_seen' | 'last_conversation' | 'learning_time'

/**
 * Gap: what lists and headers show about a device besides its own record, so
 * that a page of rows is one request. Fields a device has no use for are absent.
 */
export interface DeviceSummary {
  values: Record<string, PropertyReport>
  active_alarms: number
  alarm_level: AlarmLevel | null
  /** Voice devices. */
  talking?: boolean
  conversations_today?: number
  last_conversation_at?: string | null
  character?: { id: Id; name: string; hue: number } | null
  /** Gateways. */
  instruments_total?: number
  instruments_answering?: number
  /** Learning devices. */
  learning_minutes_today?: number
  items_total?: number
  recognised_today?: number
  mode?: 'bilingual' | 'single' | 'reading'
  recent_items?: LearningItem[]
}

/** `never`: no gateway has connected yet; `offline`: some are not online. */
export type SiteState = 'ok' | 'warning' | 'critical' | 'offline' | 'never'

export interface SiteReason {
  code: 'gateway_offline' | 'instrument_silent' | 'alarm'
  device_name: string
}

/** Gap: the sites, gateways and instruments of one line, as a tree. */
export interface SiteNode {
  id: Id
  name: string
  state: SiteState
  reasons: SiteReason[]
  /** Of its gateways, filtered or not. */
  total: number
  offline: number
  gateways: { device: Device; instruments: Device[] }[]
}

export interface TreeQuery {
  categories: string[]
  search?: string
  group_id?: Id
  alarm?: DeviceQuery['alarm']
  silent?: boolean
}

export interface Series {
  labels: string[]
  values: number[]
}

export interface Slice {
  id: string
  label: string
  value: number
  hue?: number
}

/**
 * Gap: the figures of one product line, by name. A console module reads the
 * names it knows; the generic console reads the ones every line has.
 */
export interface LineMetrics {
  values: Record<string, number>
  series: Record<string, Series>
  breakdowns: Record<string, Slice[]>
}

export type Transport = 'websocket' | 'mqtt' | 'tcp' | 'https'
export type Media = 'audio' | 'video' | 'image'

export type ProtocolTraits = Omit<Schemas['Protocol'], 'key' | 'name'>

/** Gap: what the installed protocol adapters can do. */
export interface ProtocolAdapter {
  id: string
  /** The server's display name, when it has one. */
  name?: string
  /** What the server says about the adapter, for whoever creates a product. */
  traits?: ProtocolTraits
  /** Everything below is in the fake catalogue only; the API says less. */
  details?: {
    transports: Transport[]
    opened_by: 'device' | 'platform'
    media: Media[]
    sub_devices: boolean
    /** Devices connect only while in use, so being offline is normal. */
    on_demand: boolean
    config: ('activation' | 'link' | 'point_table' | 'credentials' | 'topics')[]
    capabilities: Capability[]
    provisioning: ProvisioningMode[]
    state: 'built' | 'building'
  }
}

/** Gap: the installed capability plugins. */
export interface CapabilityPlugin {
  id: Capability
  name?: string
  details?: {
    requires_media: Media[]
    requires_sub_devices: boolean
    requires: Capability[]
    state: 'built' | 'building'
  }
}

/** What a new product of a kind of hardware starts with, as the server knows it. */
export interface CatalogKind {
  key: string
  name: string
  protocol: string | null
  capabilities: Capability[]
  provisioning: ProvisioningMode
}

export interface Catalog {
  protocols: ProtocolAdapter[]
  capabilities: CapabilityPlugin[]
  /** With the API: the kinds a product can be of. The fake backend takes any. */
  kinds?: CatalogKind[]
  /** The thing model a new product of a category starts with, where there is one. */
  suggested?: Record<string, ThingModel>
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

/** How a command went, as the platform reports it. */
export type CommandOutcome = 'applied' | 'mismatch' | 'queued' | 'refused' | 'unknown' | 'expired' | 'cancelled'

export interface PendingCommand {
  id: Id
  device_id: Id
  kind: 'set_property' | 'invoke_service'
  /** The service, for a service call. */
  service?: string
  /** Properties written, or arguments of a call; a null value is not shown by the server. */
  args: { name: string; value: string | null }[]
  outcome: CommandOutcome
  error_code?: string
  created_at: string
  expires_at: string
  /** What the device answered; shown as text. */
  result?: unknown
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

/** An entry of the live message stream of a device. */
export type DeviceMessage = Schemas['DeviceMessage']
export type MessageKind = DeviceMessage['kind']
export type WatchEndReason = Schemas['DeviceMessagesEnd']['reason']
export type WatchEvent =
  | ({ type: 'watching' } & Schemas['DeviceMessageWatching'])
  | ({ type: 'entries' } & Schemas['DeviceMessages'])
  | ({ type: 'skipped' } & Schemas['DeviceMessagesSkipped'])
  | ({ type: 'end' } & Schemas['DeviceMessagesEnd'])
export type ClaimState = Schemas['ClaimCodeState']

export type AlarmLevel = 'critical' | 'warning' | 'info'

export interface Alarm {
  id: Id
  device_id: Id
  device_name: string
  category: string
  title: string
  level: AlarmLevel
  active: boolean
  started_at: string
  acknowledged: boolean
  /** To how many people it was pushed; absent where there is no push. */
  push?: { sent: number; failed: number; waiting: number }
}

export type Comparison = '>' | '>=' | '<' | '<='

export interface AlarmRule {
  id: Id
  product_id: Id
  /** Null: every device of the product. */
  device_id: Id | null
  property: string
  comparison: Comparison
  threshold: number
  clear_threshold: number
  severity: AlarmLevel
  enabled: boolean
}

export type AlarmRuleInput = Omit<AlarmRule, 'id' | 'clear_threshold'> & { clear_threshold: number | null }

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
  /** Whether a wake word is answered; yes when left out. */
  wake_reply?: boolean
  /** Whether answers are started before the end of speech is certain; yes when left out. */
  instant_reply?: boolean
  is_template: boolean
  /** Gap: names of the products that use it by default. */
  default_for: string[]
}

export type AgentInput = Omit<Agent, 'id' | 'is_template' | 'default_for'>

export interface NewDevice {
  product_id: Id
  /** How the device identifies itself; the serial number when left out. */
  device_key?: string
  /** Behind a gateway: which one, and the address there. */
  parent_id?: Id | null
  address?: string
  serial_number: string
  name: string
  group_id: Id | null
}

/** How a reset or deletion of a device went: what it took away. */
export type DeviceRemoval = Schemas['DeviceRemoval']

/** A table of devices to register: the server reads the CSV. */
export interface ImportRequest {
  product_key: string
  csv: string
  /** Check and report, register nothing. */
  dry_run: boolean
}

export type ImportReport = Schemas['DeviceImportReport']

/** The code with which an app user binds a registered device. Shown once, kept nowhere. */
export type ClaimCode = Schemas['ClaimCode']

/** A tenant's own category of hardware. */
export type OwnCategory = Schemas['CategoryOwn']

export interface CategoryInput {
  key: string
  names: Record<string, string>
  icon: string
  color: string
}

/** How the app shows a product. Absent members are left to the server. */
export type Display = Schemas['ProductDisplaySettings']
export type DisplaySection = Schemas['DisplaySectionSettings']
