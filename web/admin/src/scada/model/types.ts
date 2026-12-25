// The screen document and the symbol interface. This is aiiot's own format: the
// editing canvas is only a view of it, so the canvas library can be replaced.
import type { ThingProperty } from '@/api/types'

/** Bumped when a stored document needs migrating. */
export const SCHEMA_VERSION = 1

export type ScreenKind = 'mimic' | 'wall'

export interface ScreenDocument {
  schema: typeof SCHEMA_VERSION
  kind: ScreenKind
  width: number
  height: number
  /** Parameters of the template: a screen never names a device. */
  roles: RoleDef[]
  layers: Layer[]
  /** Back to front. */
  nodes: ScreenNode[]
  links: ScreenLink[]
}

export interface RoleDef {
  id: string
  label: string
  /** Key of the product a device must be of to fill the role. */
  product: string
}

export interface Layer {
  id: string
  name: string
  visible: boolean
  locked: boolean
}

export interface ReadBinding {
  role: string
  /** A property of the role's thing model. */
  property: string
}

/** Kept apart from read bindings: reading never implies writing. */
export interface WriteBinding {
  role: string
  property: string
  /** What to do when the device is not connected, chosen by the designer. */
  offline: 'refuse' | 'queue'
  queueMinutes: number
}

export type PropValue = string | number | boolean

export interface ScreenNode {
  id: string
  symbol: string
  symbolVersion: number
  x: number
  y: number
  width: number
  height: number
  /** Degrees, clockwise, around the centre. */
  rotation: number
  layer: string
  group: string | null
  props: Record<string, PropValue>
  /** State input of the symbol to the property that feeds it. */
  inputs: Record<string, ReadBinding>
  /** Action of the symbol to the property it writes. */
  actions: Record<string, WriteBinding>
}

export type LinkKind = 'pipe' | 'wire'

export interface LinkEnd {
  node: string
  port: string
}

export interface Point {
  x: number
  y: number
}

export interface ScreenLink {
  id: string
  kind: LinkKind
  layer: string
  from: LinkEnd
  to: LinkEnd
  /** Corners placed by hand; empty means routed automatically. */
  vertices: Point[]
  /** The medium or current flows while this is true (or above zero). */
  flow: ReadBinding | null
}

export interface Version {
  number: number
  publishedAt: string
  readonly document: ScreenDocument
}

export interface Screen {
  id: string
  name: string
  /** The product line it belongs to. */
  categories: string[]
  draft: ScreenDocument
  /** The draft differs from the latest version. */
  dirty: boolean
  updatedAt: string
  /** Immutable once published. */
  versions: Version[]
  /** Roles filled by hand, per site. Instance data, not part of a version. */
  assignments: Record<string, Record<string, string>>
}

// Symbols: an SVG drawing plus a typed interface. No scripts.

/** An SVG element as data; the same tree feeds the editor and the runtime. */
export interface Shape {
  tagName: string
  attrs?: Record<string, string | number>
  /** Name the rules refer to. */
  part?: string
  textContent?: string
  children?: Shape[]
}

export interface InputDef {
  id: string
  type: 'bool' | 'number' | 'any'
}

export interface PropDef {
  id: string
  type: 'text' | 'number' | 'boolean' | 'select' | 'image'
  default: PropValue
  options?: string[]
}

export interface ActionDef {
  id: string
  /** `switch` writes true or false; `setpoint` writes a number typed in. */
  kind: 'switch' | 'setpoint'
}

export interface PortDef {
  id: string
  /** Position as a fraction of the box. */
  x: number
  y: number
  side: 'top' | 'right' | 'bottom' | 'left'
}

export type Condition = { input: string } & (
  | { is: boolean }
  | { above: number }
  | { below: number }
)

/** How state turns into appearance. Declarative: there is nothing to execute. */
export type Rule =
  | { kind: 'class'; when: Condition; part: string; name: string }
  | { kind: 'text'; input: string; part: string }
  | { kind: 'fill'; input: string; part: string; min: string; max: string }
  | { kind: 'turn'; input: string; part: string; min: string; max: string; from: number; to: number; cx: number; cy: number }

export interface SymbolDef {
  id: string
  version: number
  group: 'electrical' | 'process' | 'display' | 'control'
  width: number
  height: number
  inputs: InputDef[]
  props: PropDef[]
  actions: ActionDef[]
  ports: PortDef[]
  /** Kind of line a connection from its ports makes. */
  medium: LinkKind
  /** Drawn by an HTML component on top of the SVG at run time. */
  widget?: 'trend' | 'alarms'
  draw: (props: Record<string, PropValue>, width: number, height: number) => Shape[]
  rules: Rule[]
}

// Live data.

export type LiveQuality = 'good' | 'uncertain' | 'bad' | 'stale'

export interface LiveValue {
  value: number | string | boolean | null
  quality: 'good' | 'uncertain' | 'bad'
  /** Milliseconds since the epoch, when the device measured it. */
  time: number
}

export interface LiveDevice {
  online: boolean
  values: Record<string, LiveValue>
}

export interface LiveAlarm {
  id: string
  deviceId: string
  deviceName: string
  title: string
  level: 'critical' | 'warning'
  since: number
}

export interface LiveFrame {
  /** Server time of the frame. */
  time: number
  devices: Record<string, LiveDevice>
  alarms: LiveAlarm[]
  /** Recent numbers per `device.property`, for trends. */
  history: Record<string, (number | null)[]>
}

// What a screen is opened against.

export interface ScadaProduct {
  key: string
  name: string
  properties: ThingProperty[]
  /** The product-level opt-in to control over an unencrypted link. */
  allowUnencryptedControl: boolean
}

export interface SiteDevice {
  id: string
  name: string
  product: string
  /** Address on the gateway's bus; orders devices of one product. */
  address: string
  online: boolean
  encrypted: boolean
}

export interface Site {
  id: string
  name: string
  devices: SiteDevice[]
}

export type Permission = 'view' | 'edit' | 'operate'
