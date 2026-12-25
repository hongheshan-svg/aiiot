// What a product line's console module contributes. The shell, the router and
// the shared pages know this contract only; they never name a kind of hardware.
import type { Component } from 'vue'
import type { Alarm, Capability, CategoryInfo, Device, DeviceQuery, DeviceSort, DeviceSummary, LineMetrics, Product, ProvisioningMode, SiteNode, Tone } from '@/api/types'

export type Loader = () => Promise<{ default: Component }>

export interface MenuEntry {
  /** The address under the line, and the label `ws.<module>.menu.<id>`. */
  id: string
  icon: string
  /** `dashboard`, `devices` and `products` are pages of every line. */
  page?: Loader
  visible?: (line: Line) => boolean
  /** Offered only with this permission; the server checks again. */
  permission?: string
}

export interface FilterOption {
  value: string
  label: string
}

/** What the shared list has read, for filters and cells that depend on it. */
export interface ListContext {
  line: Line
  products: Product[]
  agents: { id: string; name: string }[]
  groups: { id: string; name: string; parent_id: string | null }[]
  metrics: LineMetrics | undefined
  t: (key: string, named?: Record<string, unknown>) => string
}

export interface FilterDef {
  id: string
  /** A message key; also the "any" option of a select. */
  label: string
  /** Options make it a select; without them it is a checkbox. */
  options?: (context: ListContext) => FilterOption[]
  toQuery: (value: string) => Partial<DeviceQuery>
}

export interface ColumnDef {
  id: string
  /** A message key, or the text itself when it comes from a thing model. */
  label: string
  literal?: boolean
  minWidth: number
  /** Narrower windows than this drop the column. */
  from?: number
}

/** A row of a list; in a tree, a site row has `site` and no device. */
export interface ListRow {
  id: string
  device?: Device
  product?: Product
  summary?: DeviceSummary
  site?: SiteNode
  children?: ListRow[]
}

/** What a module's dashboard receives; the page handles loading and errors. */
export interface DashboardProps {
  line: Line
  metrics: LineMetrics
  alarms: Alarm[]
  products: Product[]
}

export interface ListDefinition {
  /** Sites, gateways and instruments as a tree instead of pages of rows. */
  tree?: boolean
  columns: (context: ListContext) => ColumnDef[]
  filters: FilterDef[]
  sorts: DeviceSort[]
  /** Draws every column's cell; props: `column` (its id) and `row`. */
  cell: Component
}

export interface HeaderProps {
  device: Device
  product: Product
  summary: DeviceSummary | undefined
  parent: Device | null
  /** Instruments of a gateway, with their products and summaries. */
  children: ListRow[]
  /** Sample data: nothing may be sent. */
  preview?: boolean
}

export interface Headline {
  /** A message key. */
  label: string
  value: number
  of?: number
  unit?: string
  alert?: boolean
}

export interface Workspace {
  id: string
  order: number
  /** The kinds of hardware it is made for. */
  categories: string[]
  /** Its list and headers run on what the admin API sends, not only on the fake backend. */
  fromApi?: boolean
  /** Device page traits that follow from the kind of hardware, not from a capability. */
  traits?: (category: string) => 'gateway'[]
  icon: string
  tone: Tone
  menu: MenuEntry[]
  dashboard: Loader
  list: ListDefinition
  /** The same loader must be returned for the same category. */
  header: (category: string) => Loader
  /** The two or three figures of the line's card in the platform view. */
  headline: (metrics: LineMetrics) => Headline[]
}

/** A product line of the tenant in effect: a module applied to its categories. */
export interface Line {
  id: string
  module: Workspace
  generic: boolean
  categories: string[]
  /** Generic lines only: the category's own name, from the server. */
  categoryName: string
  icon: string
  tone: Tone
  capabilities: Capability[]
  provisioning: ProvisioningMode[]
  info: CategoryInfo[]
}
