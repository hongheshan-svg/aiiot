// The only door to data. `fake` and `http` implement it; views never know which.
import type {
  Agent,
  AgentInput,
  Alarm,
  AlarmRule,
  AlarmRuleInput,
  Catalog,
  DeviceSummary,
  LineMetrics,
  NewProduct,
  Presentation,
  SiteNode,
  TreeQuery,
  ValueFailure,
  Device,
  DeviceGroup,
  DeviceQuery,
  DeviceSort,
  HistorySample,
  Id,
  ImportReport,
  ImportRequest,
  CategoryInput,
  ClaimCode,
  DeviceRemoval,
  Display,
  OwnCategory,
  LearningItem,
  LlmProfile,
  NewDevice,
  Page,
  PendingCommand,
  Product,
  PropertyReport,
  Session,
  Tenant,
  TenantContext,
  ThingModel,
  Voice,
  WatchEvent,
} from './types'
import type { AdminService } from './admin'
import type { FirmwareService } from './firmware'
import type { WakeService } from './wake'
import type { ScadaService } from '@/scada/model/service'

export interface AuthService {
  login(username: string, password: string): Promise<Session>
  logout(): Promise<void>
  /** The sign-in a reload kept, or null. */
  restore(): Promise<Session | null>
  /** Remembers the display language with the account. */
  setLocale(tag: string): Promise<void>
  /** Called when the sign-in stops being usable on its own. */
  onExpired(listener: () => void): void
}

/**
 * What a backend offers beyond the common ground. What is off shows as "not
 * available yet"; nothing is made up in its place.
 */
export interface Features {
  /** Per-kind dashboards and headers, and the figures they read. */
  lineFigures: boolean
  agents: boolean
  collection: boolean
  /** The message stream of a device. */
  events: boolean
  /** Which app user owns a device. */
  ownership: boolean
  /** A kind of hardware the server does not know yet. */
  newKind: boolean
  /** Device list filters and orders beyond the ones of the API. */
  extendedFilters: boolean
  deviceSorts: DeviceSort[]
  /** Screens run on sample data of their own, whatever the backend is. */
  sampleScreens: boolean
}

export interface TenantService {
  /** Platform administrators only. */
  list(): Promise<Tenant[]>
  context(): Promise<TenantContext>
}

export interface LineService {
  metrics(categories: string[]): Promise<LineMetrics>
}

export interface AlarmService {
  /** Alarms, newest first: the active ones unless `all`; of all categories when none are named. */
  list(categories?: string[], options?: { all?: boolean }): Promise<Alarm[]>
  acknowledge(id: Id): Promise<void>
  rules(categories: string[]): Promise<AlarmRule[]>
  createRule(input: AlarmRuleInput): Promise<AlarmRule>
  /** Product, device and property stay. */
  updateRule(id: Id, input: AlarmRuleInput): Promise<AlarmRule>
  removeRule(id: Id): Promise<void>
}

export interface CatalogService {
  get(): Promise<Catalog>
}

export interface DeviceService {
  list(query: DeviceQuery): Promise<Page<Device>>
  get(id: Id): Promise<Device>
  groups(): Promise<DeviceGroup[]>
  createGroup(name: string, parentId: Id | null): Promise<void>
  renameGroup(id: Id, name: string): Promise<void>
  removeGroup(id: Id): Promise<void>
  update(id: Id, patch: Partial<Pick<Device, 'name' | 'group_id' | 'status' | 'agent_id'>>): Promise<Device>
  summaries(ids: Id[]): Promise<Record<Id, DeviceSummary>>
  tree(query: TreeQuery): Promise<SiteNode[]>
  /**
   * Both take away what the device's holder had. `confirm` is the device key,
   * typed again, and needed while somebody holds it (`device.bound`); `attempt`
   * names one confirmed request.
   */
  reset(id: Id, confirm: string | undefined, attempt: string): Promise<DeviceRemoval>
  remove(id: Id, confirm: string | undefined, attempt: string): Promise<DeviceRemoval>
  createClaimCode(id: Id, expiresInSeconds?: number): Promise<ClaimCode>
  /** Up to 100 devices; all or none, a refusal naming them as `device_ids.<n>`. */
  createClaimCodes(ids: Id[], expiresInSeconds?: number): Promise<ClaimCode[]>
  revokeClaimCode(id: Id): Promise<void>
  setStatus(ids: Id[], status: 'active' | 'disabled'): Promise<void>
  move(ids: Id[], groupId: Id | null): Promise<void>
  create(input: NewDevice): Promise<Device>
  /** All rows or none; `attempt` makes a repeated import get the first report. */
  import(request: ImportRequest, attempt: string): Promise<ImportReport>
  properties(id: Id): Promise<PropertyReport[]>
  /** The latest values and, by property, why the last change was given up. */
  data(id: Id): Promise<{ reports: PropertyReport[]; failed: Record<string, ValueFailure> }>
  history(id: Id, propertyId: string, hours: number): Promise<HistorySample[]>
  commands(id: Id, cursor?: string): Promise<Page<PendingCommand>>
  /** Behind a gateway at an address, or back to standing alone with a null parent. */
  moveToGateway(id: Id, parentId: Id | null, address: string, confirm?: string): Promise<Device>
  setProperty(id: Id, propertyId: string, value: number | string | boolean): Promise<PendingCommand>
  invoke(id: Id, serviceId: string, args: Record<string, unknown>): Promise<PendingCommand>
  cancelCommand(deviceId: Id, commandId: Id): Promise<void>
  /**
   * The live message stream of a device, until `signal` aborts or the server
   * ends it. Nothing of it is stored, on the server or here.
   */
  watch(id: Id, on: (event: WatchEvent) => void, signal: AbortSignal): Promise<void>
  learningItems(id: Id): Promise<LearningItem[]>
  removeLearningItem(itemId: Id): Promise<void>
}

export interface ProductService {
  list(): Promise<Product[]>
  get(id: Id): Promise<Product>
  create(input: NewProduct): Promise<Product>
  updateThingModel(id: Id, model: ThingModel, presentation?: Presentation): Promise<Product>
  updatePresentation(id: Id, presentation: Presentation): Promise<Product>
  update(id: Id, patch: ProductPatch): Promise<Product>
  /** Adds what the category has and the product has not; says what that was. */
  applyDefaults(id: Id): Promise<AddedDefaults>
  display(id: Id): Promise<Display>
  /** Replaces the settings; `{}` clears them. */
  setDisplay(id: Id, display: Display): Promise<Display>
}

export interface CategoryService {
  list(): Promise<OwnCategory[]>
  create(input: CategoryInput): Promise<OwnCategory>
  /** The key is fixed. */
  update(id: Id, input: Omit<CategoryInput, 'key'>): Promise<OwnCategory>
  remove(id: Id): Promise<void>
}

export type ProductPatch = Partial<Pick<Product, 'require_proof' | 'default_agent_id' | 'allow_plaintext_control'>> & {
  /** The raw configuration of the protocol adapter. */
  protocol_config?: Record<string, unknown>
}

export interface AddedDefaults {
  capabilities: string[]
  properties: string[]
  reads: string[]
  writes: string[]
  services: string[]
}

export interface AgentService {
  list(): Promise<Agent[]>
  voices(): Promise<Voice[]>
  llmProfiles(): Promise<LlmProfile[]>
  create(input: AgentInput): Promise<Agent>
  update(id: Id, input: AgentInput): Promise<Agent>
  remove(id: Id): Promise<void>
}

export interface Services {
  features: Features
  auth: AuthService
  tenants: TenantService
  lines: LineService
  alarms: AlarmService
  catalog: CatalogService
  devices: DeviceService
  products: ProductService
  categories: CategoryService
  agents: AgentService
  scada: ScadaService
  admin: AdminService
  firmware: FirmwareService
  wake: WakeService
}

/** A failed request: `code` is stable, the console maps it to its own copy. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    /** What was refused in the request, by dotted path in the body. */
    readonly fields: FieldProblem[] = [],
  ) {
    super(code)
    this.name = 'ApiError'
  }
}

export interface FieldProblem {
  field: string
  code: string
  /** Technical text in English, for the person who configures. */
  detail?: string
}
