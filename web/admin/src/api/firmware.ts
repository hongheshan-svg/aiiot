// Firmware: the library, upgrade campaigns and the upgrade of one device. The
// shapes are the API's own; both backends implement this one interface.
import type { Schemas } from './http/contract'
import type { Page } from './types'

export type Firmware = Schemas['Firmware']
export type FirmwareStatus = Firmware['status']
export type FirmwareKind = Firmware['kind']
export type Campaign = Schemas['FirmwareCampaign']
export type CampaignStatus = Campaign['status']
export type Progress = Schemas['FirmwareProgress']
export type VersionCount = Schemas['FirmwareVersionCount']
export type FirmwareLimits = Schemas['FirmwareLimits']
export type NewCampaign = Schemas['NewFirmwareCampaign']
export type CampaignUpdate = Schemas['FirmwareCampaignUpdate']
export type Upgrade = Schemas['FirmwareUpgrade']
export type UpgradeState = Schemas['FirmwareUpgradeState']
export type DeviceFirmware = Schemas['DeviceFirmwareState']

/** What an upload carries besides the file. */
export interface FirmwareUpload {
  file: File
  product_id: string
  version: string
  component?: string
  board_type?: string
  kind?: FirmwareKind
  chip?: string
  project_name?: string
  min_version?: string
  release_notes?: Record<string, string>
}

export interface UploadControl {
  /** Share of the file that has left, 0 to 1. */
  onProgress?: (share: number) => void
  signal?: AbortSignal
}

export interface FirmwareService {
  /** Every image of the tenant. */
  list(): Promise<Firmware[]>
  limits(): Promise<FirmwareLimits>
  /** How many active devices run each version. */
  versions(): Promise<VersionCount[]>
  upload(input: FirmwareUpload, control?: UploadControl): Promise<Firmware>
  setNotes(id: string, notes: Record<string, string>): Promise<Firmware>
  /** Drafts only. */
  remove(id: string): Promise<void>
  release(id: string): Promise<Firmware>
  withdraw(id: string): Promise<Firmware>

  campaigns(): Promise<Campaign[]>
  campaign(id: string): Promise<Campaign>
  /** `attempt` names one confirmed request, so that a retry of it is not a second one. */
  createCampaign(input: NewCampaign, attempt: string): Promise<Campaign>
  updateCampaign(id: string, patch: CampaignUpdate): Promise<Campaign>
  act(id: string, action: 'start' | 'pause' | 'resume' | 'end'): Promise<Campaign>
  campaignDevices(id: string, query: { status?: UpgradeState; cursor?: string }): Promise<Page<Upgrade>>

  deviceState(deviceId: string): Promise<DeviceFirmware>
  upgradeDevice(deviceId: string, input: { firmware_id?: string; reinstall?: boolean }, attempt: string): Promise<void>
  cancelDevice(deviceId: string): Promise<void>
}
