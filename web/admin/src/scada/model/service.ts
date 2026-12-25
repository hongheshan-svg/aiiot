// What the console asks the server about screens. The real API does not exist.
import type { Command } from './command'
import type { LiveFrame, Permission, ScadaProduct, Screen, ScreenDocument, ScreenKind, Site } from './types'

export interface ScadaContext {
  products: ScadaProduct[]
  sites: Site[]
}

export interface ShareLink {
  token: string
  screenId: string
  version: number
  siteId: string
  /** Role to device, fixed when the link was made. */
  assignments: Record<string, string>
  expiresAt: string
  /** Origins allowed to show the link in a frame; empty allows none. */
  embedOrigins: string[]
  createdAt: string
}

/** All a shared view may see: one version, one site, nothing else. */
export interface SharedScreen {
  name: string
  version: number
  document: ScreenDocument
  site: Site
  assignments: Record<string, string>
  products: ScadaProduct[]
  expiresAt: string
}

export interface ControlInput {
  siteId: string
  deviceId: string
  property: string
  value: number | boolean
  offline: 'refuse' | 'queue'
  queueMinutes: number
}

/** Switches of the prototype that stage what a real site would do on its own. */
export interface DemoConditions {
  permission: Permission
  nextResult: 'ok' | 'timeout' | 'mismatch' | 'rejected'
  encrypted: boolean
  optIn: boolean
  offline: boolean
  stalled: boolean
}

export interface Subscription {
  stop: () => void
}

export interface ScadaService {
  list(categories: string[]): Promise<Screen[]>
  get(id: string): Promise<Screen>
  create(categories: string[], kind: ScreenKind, name: string): Promise<Screen>
  saveDraft(id: string, name: string, document: ScreenDocument): Promise<Screen>
  publish(id: string): Promise<Screen>
  duplicate(id: string, name: string): Promise<Screen>
  remove(id: string): Promise<void>
  reset(): Promise<void>
  assign(id: string, siteId: string, role: string, deviceId: string | null): Promise<Screen>
  context(categories: string[]): Promise<ScadaContext>

  shares(screenId: string): Promise<ShareLink[]>
  createShare(input: Omit<ShareLink, 'token' | 'createdAt' | 'expiresAt' | 'assignments'> & { hours: number }): Promise<ShareLink>
  revokeShare(token: string): Promise<void>
  openShare(token: string): Promise<SharedScreen>

  /** Live values of one site. A shared view passes its token and gets no commands. */
  subscribe(siteId: string, onFrame: (frame: LiveFrame) => void, onCommands: (commands: Command[]) => void, shareToken?: string): Promise<Subscription>
  /** Checked again by the platform, whatever the screen showed. */
  control(input: ControlInput): Promise<Command>
  cancel(commandId: string): Promise<void>
  conditions(): Promise<DemoConditions>
  setConditions(patch: Partial<DemoConditions>): Promise<DemoConditions>
}
