// The adapters and capability plugins the platform has or is building.
import type { Catalog } from '../types'

export const catalog: Catalog = {
  protocols: [
    { id: 'xiaozhi', transports: ['websocket', 'mqtt'], opened_by: 'device', media: ['audio', 'image'], sub_devices: false, on_demand: true, config: ['activation'], capabilities: ['voice', 'camera', 'ota', 'mcp', 'telemetry', 'learning'], provisioning: ['activation_code'], state: 'built' },
    { id: 'mqtt-thing', transports: ['mqtt'], opened_by: 'device', media: [], sub_devices: true, on_demand: false, config: ['credentials', 'topics'], capabilities: ['telemetry', 'gateway', 'ota'], provisioning: ['pre_registered'], state: 'building' },
    { id: 'dtu', transports: ['tcp'], opened_by: 'device', media: [], sub_devices: true, on_demand: false, config: ['link', 'point_table'], capabilities: ['telemetry', 'gateway'], provisioning: ['pre_registered'], state: 'building' },
    { id: 'aiiot-native', transports: ['https', 'websocket'], opened_by: 'device', media: ['audio', 'video', 'image'], sub_devices: false, on_demand: false, config: ['activation'], capabilities: ['voice', 'camera', 'learning', 'ota', 'mcp', 'telemetry'], provisioning: ['activation_code', 'pre_registered'], state: 'building' },
  ],
  capabilities: [
    { id: 'voice', requires_media: ['audio'], requires_sub_devices: false, requires: [], state: 'built' },
    { id: 'mcp', requires_media: [], requires_sub_devices: false, requires: [], state: 'built' },
    { id: 'ota', requires_media: [], requires_sub_devices: false, requires: [], state: 'built' },
    { id: 'telemetry', requires_media: [], requires_sub_devices: false, requires: [], state: 'building' },
    { id: 'gateway', requires_media: [], requires_sub_devices: true, requires: ['telemetry'], state: 'building' },
    { id: 'camera', requires_media: ['image'], requires_sub_devices: false, requires: [], state: 'building' },
    { id: 'learning', requires_media: ['image'], requires_sub_devices: false, requires: ['camera'], state: 'building' },
  ],
}
