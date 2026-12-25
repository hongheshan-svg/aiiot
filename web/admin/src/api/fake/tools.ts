// What the demo's devices report as tools, and what a category adds to a
// product. Loaded on first use.
import type { AddedDefaults } from '../services'
import type { Device, DeviceService, Id, Product, ThingModel, ThingService, ValueFailure } from '../types'
import { ago } from './seed'

/** What the demo's voice devices report over MCP, once they have been online. */
const toolsOf = (product: Product, d: Device): ThingService[] => {
  if (!product.capabilities.includes('mcp') || !d.activated_at) return []
  const tool = (id: string, description: string, properties: Record<string, unknown>, required = Object.keys(properties)): ThingService => ({
    id, name: id, source: 'mcp', description, input_schema: { type: 'object', properties, required },
  })
  return [
    tool('self.get_device_status', 'Reads the speaker, screen and battery.', {}),
    tool('self.audio_speaker.set_volume', 'Sets the speaker volume.', { volume: { type: 'integer', minimum: 0, maximum: 100 } }),
    tool('self.screen.set_brightness', 'Sets the screen brightness.', { brightness: { type: 'integer', minimum: 0, maximum: 100 } }),
    tool('self.screen.set_theme', 'Changes the screen theme.', { theme: { type: 'string', enum: ['light', 'dark'] } }),
    tool('self.camera.take_photo', 'Takes a photo and explains it.', { question: { type: 'string' }, flash: { type: 'boolean' } }, ['question']),
    { ...tool('self.reboot', 'Restarts the device.', {}), user_only: true },
  ]
}

/** The services of one device: the product's, joined with what it reported. */
export function detailOf(product: Product, d: Device): Device {
  const declared = product.thing_model.services
  const found = toolsOf(product, d)
  const services: DeviceService[] = []
  for (const s of declared) {
    const tool = found.find((f) => f.id === s.id)
    if (tool) services.push({ ...tool, ...s, input_schema: s.input_schema ?? tool.input_schema, origin: 'both' })
    else if (s.source !== 'mcp' || !found.length) services.push({ ...s, origin: 'declared' })
  }
  for (const f of found) if (!declared.some((s) => s.id === f.id)) services.push({ ...f, origin: 'discovered' })
  return { ...d, services, tools_discovered_at: found.length ? (d.online ? ago(4) : d.last_seen_at) : null }
}

export const failedOf = (id: Id): Record<string, ValueFailure> =>
  id === 'toy-1' ? { brightness: { code: 'tool_failed', at: ago(9) } } : id === 'toy-2' ? { volume: { code: 'link_not_encrypted', at: ago(80) } } : {}

export function applyDefaults(product: Product, model: ThingModel | undefined): AddedDefaults {
  const added: AddedDefaults = { capabilities: [], properties: [], reads: [], writes: [], services: [] }
  if (!model) return added
  const next = structuredClone(product.thing_model)
  for (const p of model.properties) {
    const mine = next.properties.find((x) => x.id === p.id)
    if (!mine) {
      next.properties.push(p)
      added.properties.push(p.id)
      continue
    }
    if (mine.type !== p.type) continue
    if (!mine.read && p.read) {
      mine.read = p.read
      added.reads.push(p.id)
    }
    if (!mine.write && p.write && mine.access === 'rw') {
      mine.write = p.write
      added.writes.push(p.id)
    }
  }
  for (const s of model.services) {
    if (next.services.some((x) => x.id === s.id)) continue
    next.services.push(s)
    added.services.push(s.id)
  }
  product.thing_model = next
  return added
}
