// The only door to data. `fake` and `http` implement it; views never know which.
import type {
  Agent,
  AgentInput,
  Alarm,
  Catalog,
  DeviceSummary,
  LineMetrics,
  NewProduct,
  Presentation,
  SiteNode,
  TreeQuery,
  ChatMessage,
  ChatSession,
  Device,
  DeviceEvent,
  DeviceGroup,
  DeviceQuery,
  HistorySample,
  Id,
  ImportResult,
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
  UpgradeStatus,
  Voice,
} from './types'
import type { ScadaService } from '@/scada/model/service'

export interface AuthService {
  login(username: string, password: string): Promise<Session>
  logout(): Promise<void>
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
  /** Active alarms, newest first; all categories when none are named. */
  list(categories?: string[]): Promise<Alarm[]>
  acknowledge(id: Id): Promise<void>
}

export interface CatalogService {
  get(): Promise<Catalog>
}

export interface DeviceService {
  list(query: DeviceQuery): Promise<Page<Device>>
  get(id: Id): Promise<Device>
  groups(): Promise<DeviceGroup[]>
  update(id: Id, patch: Partial<Pick<Device, 'name' | 'group_id' | 'status' | 'agent_id'>>): Promise<Device>
  summaries(ids: Id[]): Promise<Record<Id, DeviceSummary>>
  tree(query: TreeQuery): Promise<SiteNode[]>
  remove(ids: Id[]): Promise<void>
  setStatus(ids: Id[], status: 'active' | 'disabled'): Promise<void>
  move(ids: Id[], groupId: Id | null): Promise<void>
  create(input: NewDevice): Promise<Device>
  import(productId: Id, groupId: Id | null, rows: { serial_number: string; name: string }[]): Promise<ImportResult>
  properties(id: Id): Promise<PropertyReport[]>
  history(id: Id, propertyId: string, hours: number): Promise<HistorySample[]>
  commands(id: Id): Promise<PendingCommand[]>
  setProperty(id: Id, propertyId: string, value: string): Promise<PendingCommand>
  invoke(id: Id, serviceId: string, argument: string): Promise<PendingCommand>
  cancelCommand(commandId: Id): Promise<void>
  events(id: Id): Promise<DeviceEvent[]>
  upgradeStatus(id: Id): Promise<UpgradeStatus>
  upgrade(ids: Id[]): Promise<void>
  sessions(id: Id): Promise<ChatSession[]>
  messages(sessionId: Id): Promise<ChatMessage[]>
  learningItems(id: Id): Promise<LearningItem[]>
  removeLearningItem(itemId: Id): Promise<void>
}

export interface ProductService {
  list(): Promise<Product[]>
  get(id: Id): Promise<Product>
  create(input: NewProduct): Promise<Product>
  updateThingModel(id: Id, model: ThingModel): Promise<Product>
  updatePresentation(id: Id, presentation: Presentation): Promise<Product>
  update(id: Id, patch: Partial<Pick<Product, 'require_proof' | 'default_agent_id'>>): Promise<Product>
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
  auth: AuthService
  tenants: TenantService
  lines: LineService
  alarms: AlarmService
  catalog: CatalogService
  devices: DeviceService
  products: ProductService
  agents: AgentService
  scada: ScadaService
}

/** A failed request: `code` is stable, the console maps it to its own copy. */
export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
  ) {
    super(code)
    this.name = 'ApiError'
  }
}
