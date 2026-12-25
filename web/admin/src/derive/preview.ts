// A device that does not exist, filled from the thing model, so that the real
// components can show what a product will look like.
import type { Device, DeviceSummary, Product, PropertyReport } from '@/api/types'
import { sampleValue } from './model'

export function sampleReports(product: Product, time: string): PropertyReport[] {
  return product.thing_model.properties.map((p) => ({
    property_id: p.id, value: sampleValue(p, `preview.${p.id}`), quality: 'good', device_time: time, received_at: time, backfill: false,
  }))
}

export function sampleDevice(product: Product, name: string, time: string): Device {
  return {
    id: 'preview', product_id: product.id, device_key: 'sample-0001', serial_number: 'SAMPLE-0001', name, status: 'active',
    online: true, link_encrypted: true, answering: null, last_seen_at: time, firmware_version: '1.0.0', board_type: '', ip: '198.51.100.1',
    activated_at: time, agent_id: null, language: '', parent_id: null, address: '1', group_id: null, owner_label: '', child_count: 0,
  }
}

export function sampleSummary(product: Product, names: { character: string; item: string }, time: string): DeviceSummary {
  return {
    values: Object.fromEntries(sampleReports(product, time).map((r) => [r.property_id, r])),
    active_alarms: 0,
    alarm_level: null,
    talking: false,
    conversations_today: 3,
    last_conversation_at: time,
    character: { id: 'sample', name: names.character, hue: 210 },
    instruments_total: 0,
    instruments_answering: 0,
    learning_minutes_today: 18,
    items_total: 12,
    recognised_today: 3,
    mode: 'bilingual',
    recent_items: [{ id: 'sample', device_id: 'preview', title: names.item, category: names.item, description: '', foreign_word: 'sample', hue: 210, created_at: time }],
  }
}
