// The administration pages: overview, audit log, app users, conversations,
// brands, vendor credentials, character templates, usage, accounts and tenants.
// Their shapes are the API's own, so the types are the generated ones; both
// backends implement this one interface, which is loaded on first use.
import type { Schemas } from './http/contract'
import type { Page } from './types'

export type Overview = Schemas['Overview']
export type AuditEntry = Schemas['AuditEntry']
export type AppUser = Schemas['AppUser']
export type AppUserDevice = Schemas['AppUserDevice']
export type Conversation = Schemas['Conversation']
export type Transcript = Schemas['Transcript']
export type BrandSettings = Schemas['BrandSettings']
export type BrandUpdate = Schemas['BrandUpdate']
export type BrandText = Schemas['BrandText']
export type Credential = Schemas['Credential']
export type CredentialKind = Credential['kind']
export type NewCredential = Schemas['NewCredential']
/** The speaker slots bought from a vendor that clones voices into them. */
export type VoiceSlots = Schemas['VoiceSlots']
export type CredentialUpdate = Schemas['CredentialUpdate']
export type ServiceKind = CredentialKind
export type ServiceCatalog = Schemas['ServiceCatalog']
export type ServiceProvider = Schemas['ServiceProvider']
export type ServiceField = Schemas['ServiceField']
export type ServiceOverview = Schemas['ServiceOverview']
export type ServiceState = Schemas['ServiceState']
export type ServiceReason = Schemas['ServiceReason']
export type ServiceTest = Schemas['ServiceTest']
export type ServiceTestResult = Schemas['ServiceTestResult']
export type ServiceTry = Schemas['ServiceTry']
export type ServiceTryResult = Schemas['ServiceTryResult']
export type SystemStatus = Schemas['SystemStatus']
export type AgentTemplate = Schemas['AgentTemplate']
export type TemplateInput = Schemas['NewAgentTemplate']
export type PresetVoice = Schemas['PresetVoice']
export type Usage = Schemas['Usage']
export type Account = Schemas['Account']
export type NewAccount = Schemas['NewAccount']
export type AccountUpdate = Schemas['AccountUpdate']
export type TenantRecord = Schemas['Tenant']
export type NewTenant = Schemas['NewTenant']

export interface Cursored {
  cursor?: string
  limit?: number
}

export interface AuditQuery extends Cursored {
  actor_type?: AuditEntry['actor_type']
  actor_id?: string
  action?: string
  target_type?: string
  target_id?: string
  outcome?: AuditEntry['outcome']
  from?: string
  to?: string
}

/** Whole values; they travel in a request body and nowhere else. */
export type Lookup = { phone: string } | { email: string }

export interface AdminService {
  overview(): Promise<Overview>
  auditLogs(query: AuditQuery): Promise<Page<AuditEntry>>

  appUsers(query: Cursored & { status?: AppUser['status'] }): Promise<Page<AppUser>>
  lookupAppUser(by: Lookup): Promise<AppUser | null>
  appUser(id: string): Promise<AppUser>
  appUserDevices(id: string, query: Cursored): Promise<Page<AppUserDevice>>
  setAppUserStatus(id: string, status: AppUser['status']): Promise<AppUser>
  /** `attempt` names one confirmed request, so that a retry of it is not a second one. */
  eraseAppUser(id: string, confirmUserId: string, attempt: string): Promise<void>

  conversations(of: { device_id?: string; user_id?: string }, query: Cursored): Promise<Page<Conversation>>
  conversation(id: string): Promise<Conversation>
  /** Every call is recorded in the audit log: never refresh it on a timer. */
  messages(id: string, query: Cursored): Promise<Page<Transcript>>

  brands(): Promise<BrandSettings[]>
  updateBrand(id: string, patch: BrandUpdate): Promise<BrandSettings>

  // `platform` is the platform's default, which only platform administrators
  // see and change; otherwise the tenant's own.
  credentials(query: Cursored & { kind?: CredentialKind }, platform?: boolean): Promise<Page<Credential>>
  createCredential(input: NewCredential, platform?: boolean): Promise<Credential>
  updateCredential(id: string, patch: CredentialUpdate, platform?: boolean): Promise<Credential>
  removeCredential(id: string, platform?: boolean): Promise<void>
  voiceSlots(id: string, platform?: boolean): Promise<VoiceSlots>
  setVoiceSlots(id: string, speakerIds: string[], platform?: boolean): Promise<VoiceSlots>
  serviceCatalog(): Promise<ServiceCatalog>
  serviceOverview(platform?: boolean): Promise<ServiceOverview>
  testService(input: ServiceTest, platform?: boolean): Promise<ServiceTestResult>
  tryConversation(input: ServiceTry): Promise<ServiceTryResult>
  systemStatus(): Promise<SystemStatus>

  templates(query: Cursored): Promise<Page<AgentTemplate>>
  createTemplate(input: TemplateInput): Promise<AgentTemplate>
  updateTemplate(id: string, patch: Partial<TemplateInput>): Promise<AgentTemplate>
  removeTemplate(id: string): Promise<void>
  voices(language?: string): Promise<PresetVoice[]>

  usage(range: { from?: string; to?: string }): Promise<Usage>

  /** `platform` lists or makes platform administrators, naming no tenant. */
  accounts(query: Cursored & { platform?: boolean }): Promise<Page<Account>>
  createAccount(input: NewAccount, platform?: boolean): Promise<Account>
  /** `platform` for a platform administrator's account, which belongs to no tenant. */
  updateAccount(id: string, patch: AccountUpdate, platform?: boolean): Promise<Account>

  tenantRecords(query: Cursored): Promise<Page<TenantRecord>>
  createTenant(input: NewTenant): Promise<TenantRecord>
  setTenantStatus(id: string, status: TenantRecord['status']): Promise<TenantRecord>
  /** Whether a tenant may use the platform's services. */
  setPlatformServices(id: string, allowed: boolean): Promise<TenantRecord>
}
