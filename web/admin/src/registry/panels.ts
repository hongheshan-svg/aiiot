// The device page is assembled from this list. A new kind of hardware adds a
// panel here (or reuses these); it does not add a page.
import type { Component } from 'vue'
import type { Capability, Device, Product } from '@/api/types'
import { moduleFor } from '@/workspaces/registry'

/**
 * What a panel can ask for: a capability declared by the product, or something
 * that follows from the product and device (see `traitsOf`). `*` is every device.
 */
export type Trait = Capability | 'control' | 'connected' | '*'

export interface PanelContext {
  product: Product
  device: Device
}

export interface DevicePanel {
  /** Also the `?tab=` value and the i18n key under `panels.`. */
  id: string
  trait: Trait
  order: number
  component: () => Promise<{ default: Component }>
}

export function traitsOf({ product, device }: PanelContext): Set<Trait> {
  const traits = new Set<Trait>(['*', ...product.capabilities])
  const model = product.thing_model
  if (model.services.length || device.services?.length || model.properties.some((p) => p.access === 'rw')) traits.add('control')
  // Whatever has devices behind it shows them, and so does a kind made for it.
  if (device.child_count) traits.add('gateway')
  for (const trait of moduleFor(product.category).traits?.(product.category) ?? []) traits.add(trait)
  // A sub-device has no connection of its own: its traffic is its gateway's.
  if (!device.parent_id) traits.add('connected')
  return traits
}

const registry: DevicePanel[] = []

export function registerPanel(panel: DevicePanel): void {
  if (registry.some((p) => p.id === panel.id)) throw new Error(`panel "${panel.id}" registered twice`)
  registry.push(panel)
}

/** The tabs a capability or trait brings to the device page. */
export function panelsOfTrait(trait: Trait): DevicePanel[] {
  return registry.filter((p) => p.trait === trait).sort((a, b) => a.order - b.order)
}

export function panelsFor(context: PanelContext): DevicePanel[] {
  const traits = traitsOf(context)
  return registry.filter((p) => traits.has(p.trait)).sort((a, b) => a.order - b.order)
}

registerPanel({ id: 'overview', trait: '*', order: 0, component: () => import('@/panels/OverviewPanel.vue') })
registerPanel({ id: 'conversations', trait: 'voice', order: 10, component: () => import('@/panels/ConversationsPanel.vue') })
registerPanel({ id: 'collection', trait: 'learning', order: 15, component: () => import('@/panels/CollectionPanel.vue') })
registerPanel({ id: 'data', trait: 'telemetry', order: 20, component: () => import('@/panels/DataPanel.vue') })
registerPanel({ id: 'subdevices', trait: 'gateway', order: 30, component: () => import('@/panels/SubDevicesPanel.vue') })
registerPanel({ id: 'control', trait: 'control', order: 40, component: () => import('@/panels/ControlPanel.vue') })
registerPanel({ id: 'upgrade', trait: 'ota', order: 50, component: () => import('@/panels/UpgradePanel.vue') })
registerPanel({ id: 'debug', trait: 'connected', order: 60, component: () => import('@/panels/DebugPanel.vue') })
registerPanel({ id: 'config', trait: '*', order: 70, component: () => import('@/panels/ConfigPanel.vue') })
