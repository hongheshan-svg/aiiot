// Deterministic demo data. Every person, number and address here is made up.
import type {
  AdminUser,
  Agent,
  Brand,
  CategoryInfo,
  ChatMessage,
  ChatSession,
  Device,
  DeviceGroup,
  Firmware,
  Id,
  LearningItem,
  LlmProfile,
  Alarm,
  PendingCommand,
  Presentation,
  Product,
  PropertyReport,
  Tenant,
  ThingModel,
  Voice,
} from '../types'
import { tx } from './text'

export interface TenantData {
  tenant: Tenant
  brand: Brand
  products: Product[]
  categories: Omit<CategoryInfo, 'capabilities' | 'provisioning'>[]
  alarms: Alarm[]
  groups: DeviceGroup[]
  devices: Device[]
  agents: Agent[]
  voices: Voice[]
  llms: LlmProfile[]
  firmware: Firmware[]
  commands: PendingCommand[]
  reports: Map<Id, PropertyReport[]>
  sessions: Map<Id, ChatSession[]>
  messages: Map<Id, ChatMessage[]>
  learning: Map<Id, LearningItem[]>
}

export const users: AdminUser[] = [
  { id: 'u-platform', tenant_id: null, username: 'platform', email: 'platform@example.com', role: 'platform_admin' },
  { id: 'u-admin', tenant_id: 'ten-1', username: 'admin', email: 'admin@example.com', role: 'tenant_admin' },
]

const MINUTE = 60_000
export const ago = (minutes: number) => new Date(Date.now() - minutes * MINUTE).toISOString()

/** A small seeded generator, so the demo looks the same on every load. */
export function random(seed: number): () => number {
  let state = seed >>> 0 || 1
  return () => {
    state = (state * 1664525 + 1013904223) >>> 0
    return state / 4294967296
  }
}

const rw = 'rw' as const
const r = 'r' as const

const models: Record<string, ThingModel> = {
  toy: {
    properties: [
      { id: 'volume', name: tx('音量', 'Volume'), type: 'int', access: rw, min: 0, max: 100, unit: '%' },
      { id: 'brightness', name: tx('屏幕亮度', 'Screen brightness'), type: 'int', access: rw, min: 0, max: 100, unit: '%' },
      { id: 'battery', name: tx('电量', 'Battery'), type: 'int', access: r, min: 0, max: 100, unit: '%' },
    ],
    events: [{ id: 'low_battery', name: tx('电量低', 'Battery low') }],
    services: [
      { id: 'self.audio_speaker.set_volume', name: tx('设置音量', 'Set volume'), source: 'mcp', input_schema: { type: 'object', properties: { volume: { type: 'integer' } } } },
      { id: 'self.camera.take_photo', name: tx('拍一张照片', 'Take a photo'), source: 'mcp', input_schema: { type: 'object', properties: { question: { type: 'string' } } } },
      { id: 'self.screen.set_theme', name: tx('切换屏幕主题', 'Change screen theme'), source: 'mcp', input_schema: { type: 'object', properties: { theme: { type: 'string' } } } },
    ],
  },
  gateway: {
    properties: [
      { id: 'rsrp', name: tx('信号强度 RSRP', 'Signal strength (RSRP)'), type: 'int', access: r, unit: 'dBm' },
      { id: 'sinr', name: tx('信噪比 SINR', 'Signal to noise (SINR)'), type: 'float', access: r, unit: 'dB' },
      { id: 'cpu_temp', name: tx('主板温度', 'Board temperature'), type: 'float', access: r, unit: '℃' },
      { id: 'sim_traffic', name: tx('本月流量', 'Traffic this month'), type: 'float', access: r, unit: 'MB' },
      { id: 'report_interval', name: tx('上报间隔', 'Report interval'), type: 'int', access: rw, min: 10, max: 3600, unit: 's' },
    ],
    events: [{ id: 'link_restored', name: tx('链路恢复，开始补传', 'Link restored, backfilling') }],
    services: [
      { id: 'reboot', name: tx('重启网关', 'Restart gateway'), source: 'model' },
      { id: 'sync_time', name: tx('同步时间', 'Sync clock'), source: 'model' },
    ],
  },
  meter: {
    properties: [
      { id: 'voltage_a', name: tx('A 相电压', 'Phase A voltage'), type: 'float', access: r, unit: 'V', min: 0, max: 300 },
      { id: 'current_a', name: tx('A 相电流', 'Phase A current'), type: 'float', access: r, unit: 'A', min: 0, max: 100 },
      { id: 'active_power', name: tx('有功功率', 'Active power'), type: 'float', access: r, unit: 'kW', min: 0, max: 60 },
      { id: 'energy_total', name: tx('正向有功总电能', 'Total imported energy'), type: 'float', access: r, unit: 'kWh' },
      { id: 'relay', name: tx('拉合闸', 'Relay closed'), type: 'bool', access: rw },
      { id: 'ct_ratio', name: tx('互感器变比', 'CT ratio'), type: 'int', access: rw, min: 1, max: 1000 },
    ],
    events: [{ id: 'over_voltage', name: tx('过电压', 'Over-voltage') }],
    services: [],
  },
  sensor: {
    properties: [
      { id: 'temperature', name: tx('温度', 'Temperature'), type: 'float', access: r, unit: '℃' },
      { id: 'humidity', name: tx('湿度', 'Humidity'), type: 'float', access: r, unit: '%RH' },
    ],
    events: [],
    services: [],
  },
  pump: {
    properties: [
      { id: 'running', name: tx('运行', 'Running'), type: 'bool', access: rw },
      { id: 'fault', name: tx('故障', 'Fault'), type: 'bool', access: r },
      { id: 'frequency', name: tx('运行频率', 'Frequency'), type: 'float', access: rw, min: 20, max: 50, unit: 'Hz' },
      { id: 'current_a', name: tx('电流', 'Current'), type: 'float', access: r, unit: 'A', min: 0, max: 60 },
      { id: 'pressure', name: tx('出口压力', 'Outlet pressure'), type: 'float', access: r, unit: 'MPa', min: 0, max: 1 },
    ],
    events: [],
    services: [],
  },
  level: {
    properties: [{ id: 'level', name: tx('液位', 'Level'), type: 'float', access: r, unit: 'm', min: 0, max: 5 }],
    events: [],
    services: [],
  },
  valve: {
    properties: [{ id: 'opened', name: tx('开到位', 'Open'), type: 'bool', access: rw }],
    events: [],
    services: [],
  },
  learning: {
    properties: [
      { id: 'volume', name: tx('音量', 'Volume'), type: 'int', access: rw, min: 0, max: 100, unit: '%' },
      { id: 'battery', name: tx('电量', 'Battery'), type: 'int', access: r, min: 0, max: 100, unit: '%' },
    ],
    events: [],
    services: [],
  },
  plug: {
    properties: [
      { id: 'power_on', name: tx('开关', 'Power'), type: 'bool', access: rw },
      { id: 'power', name: tx('当前功率', 'Current power'), type: 'float', access: r, unit: 'W', min: 0, max: 2500 },
      { id: 'voltage', name: tx('电压', 'Voltage'), type: 'float', access: r, unit: 'V' },
      { id: 'energy_today', name: tx('今日电量', 'Energy today'), type: 'float', access: r, unit: 'kWh' },
    ],
    events: [{ id: 'overload', name: tx('功率过载', 'Overload') }],
    services: [{ id: 'countdown', name: tx('倒计时关闭', 'Switch off after a delay'), source: 'model', input_schema: { type: 'object', properties: { minutes: { type: 'integer' } } } }],
  },
}

/** How each seeded model is shown; kept apart from the model on purpose. */
const hints: Record<string, Presentation> = {
  toy: { battery: { key: true, list: true, widget: 'gauge' }, volume: { key: true, widget: 'gauge' } },
  gateway: { rsrp: { key: true, list: true, widget: 'number' }, cpu_temp: { key: true, widget: 'number' } },
  meter: {
    voltage_a: { key: true, list: true, widget: 'gauge' },
    current_a: { key: true, list: true, widget: 'gauge' },
    active_power: { key: true, list: true, widget: 'gauge', aggregate: 'sum' },
    energy_total: { key: true, widget: 'number', aggregate: 'sum' },
    relay: { key: true, widget: 'switch' },
  },
  sensor: { temperature: { key: true, list: true, widget: 'number' }, humidity: { key: true, list: true, widget: 'number' } },
  pump: { running: { key: true, list: true, widget: 'switch' }, frequency: { key: true, widget: 'number' } },
  level: { level: { key: true, list: true, widget: 'gauge' } },
  valve: { opened: { key: true, list: true, widget: 'switch' } },
  learning: { battery: { key: true, list: true, widget: 'gauge' } },
  plug: {
    power_on: { key: true, list: true, widget: 'switch' },
    power: { key: true, list: true, widget: 'gauge', aggregate: 'sum' },
    energy_today: { key: true, list: true, widget: 'number', aggregate: 'sum' },
    voltage: { widget: 'number', aggregate: 'avg' },
  },
}

const base: Record<string, number | boolean> = {
  volume: 60, brightness: 70, battery: 82, rsrp: -86, sinr: 12.4, cpu_temp: 46.2, sim_traffic: 318.5,
  report_interval: 60, voltage_a: 229.6, current_a: 18.42, active_power: 11.7, energy_total: 48213.6,
  relay: true, ct_ratio: 40, running: true, fault: false, frequency: 38, pressure: 0.42, level: 3.1, opened: true, temperature: 24.6, humidity: 58, power_on: true, power: 640, voltage: 228.4, energy_today: 2.35,
}

type ProductSpec = Pick<Product, 'id' | 'key' | 'name' | 'category' | 'protocol' | 'capabilities' | 'provisioning'> &
  Partial<Product> & { model: keyof typeof models }

function product({ model, ...spec }: ProductSpec): Product {
  const path = spec.protocol === 'xiaozhi' ? 'xiaozhi/ota/' : `${spec.protocol}/check-in`
  return {
    require_proof: false,
    allow_plaintext_control: false,
    protocol_config: null,
    default_agent_id: null,
    board_types: [],
    status: 'active',
    check_in_url: `https://iot.example.com/d/${spec.key}/${path}`,
    device_count: 0,
    created_at: ago(60 * 24 * 90),
    thing_model: models[model]!,
    presentation: hints[model] ?? {},
    ...spec,
  }
}

const meterPoints: Product['protocol_config'] = {
  kind: 'point_table',
  version: 3,
  groups: [
    {
      id: 'fast',
      name: tx('实时量', 'Live values'),
      period_seconds: 10,
      report: 'periodic',
      points: [
        { id: 'p1', property_id: 'voltage_a', name: tx('A 相电压', 'Phase A voltage'), function_code: 3, address: 0x2000, data_type: 'uint16', byte_order: 'ABCD', scale: 0.1, offset: 0, unit: 'V', access: 'r' },
        { id: 'p2', property_id: 'current_a', name: tx('A 相电流', 'Phase A current'), function_code: 3, address: 0x2006, data_type: 'uint32', byte_order: 'ABCD', scale: 0.001, offset: 0, unit: 'A', access: 'r' },
        { id: 'p3', property_id: 'active_power', name: tx('有功功率', 'Active power'), function_code: 3, address: 0x2012, data_type: 'float32', byte_order: 'CDAB', scale: 1, offset: 0, unit: 'kW', access: 'r' },
      ],
    },
    {
      id: 'slow',
      name: tx('电能与控制', 'Energy and control'),
      period_seconds: 300,
      report: 'on_change',
      points: [
        { id: 'p4', property_id: 'energy_total', name: tx('正向有功总电能', 'Total imported energy'), function_code: 3, address: 0x4000, data_type: 'uint32', byte_order: 'ABCD', scale: 0.01, offset: 0, unit: 'kWh', access: 'r' },
        { id: 'p5', property_id: 'relay', name: tx('拉合闸', 'Relay closed'), function_code: 5, address: 0x0001, data_type: 'bit', byte_order: 'ABCD', scale: 1, offset: 0, unit: '', access: 'rw' },
        { id: 'p6', property_id: 'ct_ratio', name: tx('互感器变比', 'CT ratio'), function_code: 6, address: 0x0100, data_type: 'uint16', byte_order: 'ABCD', scale: 1, offset: 0, unit: '', access: 'rw' },
      ],
    },
  ],
}

const sensorPoints: Product['protocol_config'] = {
  kind: 'point_table',
  version: 1,
  groups: [
    {
      id: 'env',
      name: tx('环境量', 'Environment'),
      period_seconds: 60,
      report: 'periodic',
      points: [
        { id: 'p1', property_id: 'temperature', name: tx('温度', 'Temperature'), function_code: 4, address: 0, data_type: 'int16', byte_order: 'ABCD', scale: 0.1, offset: 0, unit: '℃', access: 'r' },
        { id: 'p2', property_id: 'humidity', name: tx('湿度', 'Humidity'), function_code: 4, address: 1, data_type: 'uint16', byte_order: 'ABCD', scale: 0.1, offset: 0, unit: '%RH', access: 'r' },
      ],
    },
  ],
}

const linkConfig: Product['protocol_config'] = {
  kind: 'link',
  version: 2,
  link: { access: 'mqtt_report', baud_rate: 9600, data_format: '8N1', timeout_ms: 500, retries: 2, heartbeat_seconds: 60 },
}

function industrialProducts(prefix: string): Product[] {
  return [
    product({ id: `${prefix}gw`, key: `${prefix}edge-g4`, name: tx('边缘网关 G4', 'Edge gateway G4'), category: 'industrial_gateway', protocol: 'mqtt-thing', capabilities: ['telemetry', 'gateway', 'ota'], provisioning: 'pre_registered', require_proof: true, model: 'gateway', protocol_config: linkConfig }),
    product({ id: `${prefix}meter`, key: `${prefix}meter-m3`, name: tx('三相多功能电表 M3', 'Three-phase meter M3'), category: 'field_meter', protocol: 'dtu', capabilities: ['telemetry'], provisioning: 'pre_registered', model: 'meter', protocol_config: meterPoints }),
    product({ id: `${prefix}sensor`, key: `${prefix}sensor-t2`, name: tx('温湿度变送器 T2', 'Temperature and humidity sensor T2'), category: 'field_meter', protocol: 'dtu', capabilities: ['telemetry'], provisioning: 'pre_registered', model: 'sensor', protocol_config: sensorPoints }),
    product({ id: `${prefix}pump`, key: `${prefix}pump-p1`, name: tx('水泵变频控制器 P1', 'Pump drive P1'), category: 'field_meter', protocol: 'dtu', capabilities: ['telemetry'], provisioning: 'pre_registered', model: 'pump' }),
    product({ id: `${prefix}level`, key: `${prefix}level-l1`, name: tx('液位变送器 L1', 'Level transmitter L1'), category: 'field_meter', protocol: 'dtu', capabilities: ['telemetry'], provisioning: 'pre_registered', model: 'level' }),
    product({ id: `${prefix}valve`, key: `${prefix}valve-v1`, name: tx('电动阀 V1', 'Motorised valve V1'), category: 'field_meter', protocol: 'dtu', capabilities: ['telemetry'], provisioning: 'pre_registered', model: 'valve' }),
  ]
}

function device(spec: Partial<Device> & Pick<Device, 'id' | 'product_id' | 'name'>): Device {
  return {
    device_key: spec.id,
    serial_number: '',
    status: 'active',
    online: false,
    answering: spec.parent_id ? true : null,
    link_encrypted: null,
    last_seen_at: ago(3),
    firmware_version: '',
    board_type: '',
    ip: '',
    activated_at: ago(60 * 24 * 30),
    agent_id: null,
    language: '',
    parent_id: null,
    address: '',
    group_id: null,
    owner_label: '',
    child_count: 0,
    ...spec,
  }
}

function reportsFor(d: Device, model: ThingModel, rand: () => number): PropertyReport[] {
  if (d.status === 'inactive') return []
  const minutes = d.online ? 0.2 : 190
  return model.properties.map((p) => {
    const b = base[p.id] ?? 0
    const jitter = b as number
    const precision = p.type === 'int' ? 1 : 100
    const value = typeof b === 'boolean' || p.access === 'rw' ? b : Math.round(jitter * (0.96 + rand() * 0.08) * precision) / precision
    const time = ago(minutes + rand() * 0.5)
    return { property_id: p.id, value, quality: d.online ? 'good' : 'uncertain', device_time: time, received_at: time, backfill: false }
  })
}

function empty(tenant: Tenant, brand: Brand): TenantData {
  return {
    tenant, brand, products: [], categories: [], alarms: [], groups: [], devices: [], agents: [], voices: [], llms: [], firmware: [],
    commands: [], reports: new Map(), sessions: new Map(), messages: new Map(), learning: new Map(),
  }
}

/** A gateway and the meters on its bus. */
function site(data: TenantData, prefix: string, n: number, name: string, groupId: Id, online: boolean, meters: number): void {
  const gwId = `${prefix}gw-${n}`
  const sn = `G4${prefix.length}${String(n).padStart(6, '0')}`
  data.devices.push(
    device({ id: gwId, product_id: `${prefix}gw`, name, serial_number: sn, device_key: sn.toLowerCase(), group_id: groupId, online, last_seen_at: online ? ago(0.3) : ago(190), firmware_version: n % 3 === 0 ? '1.3.2' : '1.4.0', board_type: 'g4-4g', ip: `198.51.100.${10 + n}` }),
  )
  for (let i = 1; i <= meters; i++) {
    const sensor = i === meters && meters > 3
    const answering = !(n === 1 && i === 3)
    data.devices.push(
      device({
        id: `${gwId}-m${i}`,
        product_id: `${prefix}${sensor ? 'sensor' : 'meter'}`,
        name: sensor ? tx(`配电室温湿度 ${n}-${i}`, `Switch room climate ${n}-${i}`) : tx(`${n} 号柜 ${i} 路电表`, `Cabinet ${n}, feeder ${i} meter`),
        serial_number: `${sensor ? 'T2' : 'M3'}${String(n * 100 + i).padStart(6, '0')}`,
        device_key: `${gwId}/${i}`,
        parent_id: gwId,
        address: String(i),
        group_id: groupId,
        online: online && answering,
        answering,
        last_seen_at: online && answering ? ago(0.3) : ago(answering ? 190 : 47),
      }),
    )
  }
}

/**
 * Identical sites for the screens: switch rooms and pumping stations. Added
 * after the others, so that the seeded alarms stay on the same devices.
 */
function screenSites(data: TenantData, prefix: string): void {
  type Part = [product: string, zh: string, en: string]
  const room: Part[] = [
    ['meter', '进线柜电表', 'incoming meter'],
    ['meter', '出线 1 电表', 'feeder 1 meter'],
    ['meter', '出线 2 电表', 'feeder 2 meter'],
    ['meter', '出线 3 电表', 'feeder 3 meter'],
    ['sensor', '室内温湿度', 'room climate'],
  ]
  const station: Part[] = [
    ['pump', '1 号水泵', 'pump 1'],
    ['pump', '2 号水泵', 'pump 2'],
    ['level', '清水池液位', 'tank level'],
    ['valve', '进水阀', 'inlet valve'],
    ['meter', '总电表', 'station meter'],
    ['sensor', '泵房温湿度', 'pump house climate'],
  ]
  const add = (id: string, zh: string, en: string, groupId: Id, parts: Part[], silent: number) => {
    data.devices.push(device({ id, product_id: `${prefix}gw`, name: tx(`${zh}网关`, `${en} gateway`), serial_number: id.toUpperCase(), device_key: id, group_id: groupId, online: true, last_seen_at: ago(0.2), firmware_version: '1.4.0', board_type: 'g4-4g', ip: '198.51.100.90' }))
    parts.forEach(([product, czh, cen], i) => {
      const answering = i + 1 !== silent
      data.devices.push(device({ id: `${id}-${i + 1}`, product_id: `${prefix}${product}`, name: tx(`${zh}${czh}`, `${en} ${cen}`), serial_number: `${id.toUpperCase()}-${i + 1}`, device_key: `${id}/${i + 1}`, parent_id: id, address: String(i + 1), group_id: groupId, online: answering, answering, last_seen_at: ago(answering ? 0.2 : 47) }))
    })
  }
  const rooms: Id[] = ['grp-b1', 'grp-b2', 'grp-cool']
  rooms.forEach((g, i) => add(`${prefix}room-${i + 1}`, `${i + 1} 号配电室`, `Switch room ${i + 1}`, g, room, i === 1 ? 4 : 0))
  const stations = [['东区', 'East'], ['西区', 'West'], ['南区', 'South']] as const
  stations.forEach(([zh, en], i) => add(`${prefix}station-${i + 1}`, `${zh}加压泵站`, `${en} booster station`, 'grp-south', station, i === 2 ? 2 : 0))
}

function industrialCategories(): TenantData['categories'] {
  return [
    { key: 'industrial_gateway', name: tx('工业网关', 'Industrial gateways'), icon: 'wifi', tone: 'orange' },
    { key: 'field_meter', name: tx('现场仪表', 'Field instruments'), icon: 'gauge', tone: 'green' },
  ]
}

function industrialGroups(): DeviceGroup[] {
  return [
    { id: 'grp-east', parent_id: null, name: tx('华东园区', 'East campus'), device_count: 0 },
    { id: 'grp-b1', parent_id: 'grp-east', name: tx('1 号厂房', 'Building 1'), device_count: 0 },
    { id: 'grp-b2', parent_id: 'grp-east', name: tx('2 号厂房', 'Building 2'), device_count: 0 },
    { id: 'grp-cool', parent_id: 'grp-east', name: tx('中央冷站', 'Chiller plant'), device_count: 0 },
    { id: 'grp-south', parent_id: null, name: tx('华南泵站', 'South pumping stations'), device_count: 0 },
  ]
}

function finish(data: TenantData): TenantData {
  const rand = random(7)
  const byProduct = new Map(data.products.map((p) => [p.id, p]))
  for (const d of data.devices) {
    const p = byProduct.get(d.product_id)!
    p.device_count++
    if (d.parent_id) {
      const parent = data.devices.find((x) => x.id === d.parent_id)
      if (parent) parent.child_count++
    }
    data.reports.set(d.id, reportsFor(d, p.thing_model, rand))
  }
  data.alarms = alarmsFor(data)
  return data
}

function alarmsFor(data: TenantData): Alarm[] {
  const category = new Map(data.products.map((p) => [p.id, p.category]))
  const alarms: Alarm[] = []
  const add = (d: Device | undefined, title: string, level: Alarm['level'], minutes: number, acknowledged = false) => {
    if (d) alarms.push({ id: `al-${data.tenant.id}-${alarms.length + 1}`, device_id: d.id, device_name: d.name, category: category.get(d.product_id)!, title, level, active: true, started_at: ago(minutes), acknowledged })
  }
  const gateways = data.devices.filter((d) => d.child_count > 0)
  for (const d of gateways) if (!d.online) add(d, tx('网关离线超过 3 小时', 'Gateway offline for over 3 hours'), 'critical', 190)
  for (const d of data.devices) if (d.answering === false) add(d, tx('仪表在总线上不应答', 'Instrument not answering on the bus'), 'warning', 47)
  const first = gateways[0]
  if (first) {
    add(data.devices.find((d) => d.parent_id === first.id), tx('A 相电压超过 242 V', 'Phase A voltage above 242 V'), 'warning', 26, true)
    add(data.devices.find((d) => d.parent_id === gateways[2]?.id), tx('有功功率超过需量上限', 'Active power above the demand limit'), 'critical', 12)
  }
  return alarms.sort((a, b) => b.started_at.localeCompare(a.started_at))
}

function mainTenant(): TenantData {
  const data = empty(
    { id: 'ten-1', name: tx('演示租户·全品类', 'Demo tenant, all kinds'), slug: 'demo-all', status: 'active', timezone: 'Asia/Shanghai', default_locale: 'zh-CN' },
    { name: '小伴', logo_url: null, primary_color: '#2563eb', secondary_color: '#6d4ae0' },
  )
  data.products = [
    product({ id: 'toy', key: 'story-s1', name: tx('小伴故事机 S1', 'Xiaoban story buddy S1'), category: 'ai_toy', protocol: 'xiaozhi', capabilities: ['voice', 'ota', 'mcp'], provisioning: 'activation_code', model: 'toy', default_agent_id: 'ag-bear', board_types: ['bread-compact-wifi', 'esp32s3-cam'] }),
    product({ id: 'toy-pro', key: 'story-pro', name: tx('小伴双语陪伴机器人 Pro 摄像头版（节日礼盒装 · 2027 年春季第一批次）', 'Xiaoban bilingual companion robot Pro with camera (holiday gift box, first batch of spring 2027)'), category: 'ai_toy', protocol: 'xiaozhi', capabilities: ['voice', 'ota', 'mcp'], provisioning: 'activation_code', require_proof: true, model: 'toy', default_agent_id: 'ag-teacher', board_types: ['esp32s3-cam'] }),
    ...industrialProducts(''),
    product({ id: 'learn', key: 'snap-p1', name: tx('小伴拍学机 P1', 'Xiaoban snap-and-learn P1'), category: 'learning_device', protocol: 'aiiot-native', capabilities: ['voice', 'camera', 'learning', 'ota'], provisioning: 'activation_code', model: 'learning', default_agent_id: 'ag-teacher', board_types: ['android-p1'] }),
    product({ id: 'plug', key: 'plug-p2', name: tx('智能插座 P2', 'Smart plug P2'), category: 'smart_plug', protocol: 'mqtt-thing', capabilities: ['telemetry', 'ota'], provisioning: 'pre_registered', model: 'plug' }),
  ]
  data.categories = [
    { key: 'ai_toy', name: tx('AI 玩具', 'AI toys'), icon: 'sparkle', tone: 'blue' },
    ...industrialCategories(),
    { key: 'learning_device', name: tx('拍学机', 'Learning cameras'), icon: 'camera', tone: 'purple' },
    { key: 'smart_plug', name: tx('智能插座', 'Smart plugs'), icon: 'power', tone: 'slate' },
  ]
  data.groups = industrialGroups()

  site(data, '', 1, tx('1 号厂房配电网关', 'Building 1 power gateway'), 'grp-b1', true, 5)

  const toy = (n: number, spec: Partial<Device> = {}) => {
    const mac = `02:00:5e:${[n >> 16, n >> 8, n].map((v) => (v & 255).toString(16).padStart(2, '0')).join(':')}`
    return device({
      id: `toy-${n}`,
      product_id: 'toy',
      name: tx(`故事机 ${String(n).padStart(4, '0')}`, `Story buddy ${String(n).padStart(4, '0')}`),
      device_key: mac,
      serial_number: `S1${String(n).padStart(8, '0')}`,
      firmware_version: '2.6.1',
      board_type: 'bread-compact-wifi',
      ip: '203.0.113.24',
      agent_id: 'ag-bear',
      language: 'zh-CN',
      owner_label: `+86 100****${String(n % 10000).padStart(4, '0')}`,
      ...spec,
    })
  }
  data.devices.push(
    toy(1, { name: tx('朵朵的小熊', "Duoduo's bear"), online: true, last_seen_at: ago(1), agent_id: 'ag-bear' }),
    toy(2, { name: tx('客厅故事机', 'Living room buddy'), last_seen_at: ago(60 * 26) }),
    device({ id: 'learn-1', product_id: 'learn', name: tx('乐乐的拍学机', "Lele's learning camera"), device_key: 'p1-000001', serial_number: 'P100000001', online: true, firmware_version: '0.9.3', board_type: 'android-p1', ip: '203.0.113.61', agent_id: 'ag-teacher', language: 'zh-CN', owner_label: '+86 100****0002' }),
    toy(3, { product_id: 'toy-pro', name: tx('这是一个名字非常非常长的设备，用来检查列表、详情页标题和面包屑在超长内容下是否还能看', 'A device with a very, very long name, seeded to check that lists, page titles and breadcrumbs still hold together'), online: true, board_type: 'esp32s3-cam' }),
    toy(4, { name: tx('未激活的故事机', 'Not yet activated buddy'), status: 'inactive', activated_at: null, last_seen_at: ago(8), owner_label: '', agent_id: null }),
    toy(5, { name: tx('已停用的故事机', 'Disabled buddy'), status: 'disabled', last_seen_at: ago(60 * 24 * 12) }),
  )
  site(data, '', 2, tx('华南 3 号泵站网关', 'South station 3 gateway'), 'grp-south', false, 3)
  for (let n = 3; n <= 12; n++) {
    const groups = ['grp-b1', 'grp-b2', 'grp-cool', 'grp-south']
    site(data, '', n, tx(`站点网关 ${n}`, `Site gateway ${n}`), groups[n % 4]!, n !== 7, 2 + (n % 3))
  }
  const rand = random(42)
  for (let n = 6; n <= 2300; n++) {
    const online = rand() < 0.22
    data.devices.push(toy(n, { online, last_seen_at: online ? ago(rand() * 4) : ago(30 + rand() * 9000), firmware_version: rand() < 0.3 ? '2.5.4' : '2.6.1' }))
  }
  for (let n = 2; n <= 140; n++) {
    const online = rand() < 0.4
    data.devices.push(device({ id: `learn-${n}`, product_id: 'learn', name: tx(`拍学机 ${String(n).padStart(4, '0')}`, `Learning camera ${String(n).padStart(4, '0')}`), device_key: `p1-${String(n).padStart(6, '0')}`, serial_number: `P1${String(n).padStart(8, '0')}`, online, last_seen_at: online ? ago(rand() * 4) : ago(30 + rand() * 4000), firmware_version: '0.9.3', board_type: 'android-p1', agent_id: 'ag-teacher', language: 'zh-CN', owner_label: `+86 100****${String(n).padStart(4, '0')}` }))
  }

  const rooms: [string, string][] = [['前台', 'Front desk'], ['茶水间', 'Pantry'], ['会议室', 'Meeting room'], ['机房', 'Server room'], ['打印区', 'Print corner'], ['展厅', 'Showroom']]
  for (let n = 1; n <= 24; n++) {
    const [zh, en] = rooms[(n - 1) % rooms.length]!
    const online = n % 7 !== 0
    data.devices.push(device({ id: `plug-${n}`, product_id: 'plug', name: tx(`${zh}插座 ${n}`, `${en} plug ${n}`), device_key: `p2-${String(n).padStart(5, '0')}`, serial_number: `P2${String(n).padStart(8, '0')}`, online, last_seen_at: online ? ago(rand()) : ago(60 * 5 + n), firmware_version: '1.1.0', board_type: 'plug-wifi', ip: `198.51.100.${100 + n}` }))
  }

  screenSites(data, '')
  data.voices = [
    { id: 'v-1', name: tx('温暖姐姐', 'Warm big sister'), gender: 'female', language: 'zh-CN' },
    { id: 'v-2', name: tx('活泼童声', 'Lively child'), gender: 'child', language: 'zh-CN' },
    { id: 'v-3', name: tx('沉稳叔叔', 'Calm uncle'), gender: 'male', language: 'zh-CN' },
    { id: 'v-4', name: 'Sunny', gender: 'female', language: 'en-US' },
  ]
  data.llms = [
    { id: 'llm-1', name: tx('默认模型', 'Default model') },
    { id: 'llm-2', name: tx('看图模型', 'Vision model') },
  ]
  const agent = (spec: Pick<Agent, 'id' | 'name' | 'description' | 'persona_prompt' | 'greeting' | 'language' | 'voice_id'> & Partial<Agent>): Agent => ({
    avatar_url: '', llm_profile_id: 'llm-1', memory_enabled: true, is_template: true, default_for: [], ...spec,
  })
  data.agents = [
    agent({ id: 'ag-bear', name: tx('故事熊', 'Story Bear'), description: tx('睡前讲故事，耐心回答十万个为什么', 'Bedtime stories and patient answers to endless whys'), persona_prompt: tx('你是一只爱讲故事的小熊。说话简短、温和，每次不超过三句。遇到危险话题，请孩子去找大人。', 'You are a little bear who loves telling stories. Keep it short and gentle, three sentences at most. For anything risky, ask the child to find a grown-up.'), greeting: tx('嗨，今天想听什么故事呀？', 'Hi! Which story shall we have today?'), language: '', voice_id: 'v-1' }),
    agent({ id: 'ag-teacher', name: tx('自然老师', 'Nature Teacher'), description: tx('看图认物，顺带教一个英语单词', 'Names what you show it and adds one new word'), persona_prompt: tx('你是一位自然课老师。先说看到的是什么，再讲一个有趣的知识点。', 'You teach nature class. Say what you see first, then one fun fact.'), greeting: tx('把你发现的东西给我看看吧！', 'Show me what you have found!'), language: 'zh-CN', voice_id: 'v-2', llm_profile_id: 'llm-2' }),
    agent({ id: 'ag-en', name: 'English Buddy', description: tx('只说英语的口语伙伴', 'A speaking partner that only uses English'), persona_prompt: 'You are a cheerful English speaking partner for children aged 5 to 9. Use simple words.', greeting: "Hello! Let's chat.", language: 'en-US', voice_id: 'v-4', memory_enabled: false }),
  ]

  const fw = (id: string, product_id: string, version: string, size: number, days: number, notes: string): Firmware => ({ id, product_id, version, size, release_notes: notes, released_at: ago(60 * 24 * days) })
  data.firmware = [
    fw('fw-toy', 'toy', '2.7.0', 3_420_160, 4, tx('唤醒更灵敏；修复偶发的播报卡顿。', 'Better wake word; fixes occasional stutter during playback.')),
    fw('fw-gw', 'gw', '1.4.0', 12_582_912, 20, tx('断网缓存扩大到 7 天。', 'Offline buffer extended to 7 days.')),
    fw('fw-learn', 'learn', '1.0.0', 58_720_256, 2, tx('图鉴支持离线翻看。', 'The collection can be browsed offline.')),
  ]

  data.commands = [
    { id: 'cmd-1', device_id: 'gw-2', kind: 'set_property', args: [{ name: 'report_interval', value: '30' }], outcome: 'queued', created_at: ago(40), expires_at: ago(-60 * 23) },
    { id: 'cmd-2', device_id: 'gw-2-m1', kind: 'set_property', args: [{ name: 'relay', value: 'false' }], outcome: 'queued', created_at: ago(35), expires_at: ago(-60 * 23) },
    { id: 'cmd-3', device_id: 'gw-2', kind: 'invoke_service', service: 'sync_time', args: [], outcome: 'expired', created_at: ago(60 * 50), expires_at: ago(60 * 26) },
    { id: 'cmd-4', device_id: 'gw-1', kind: 'invoke_service', service: 'sync_time', args: [], outcome: 'applied', created_at: ago(60 * 5), expires_at: ago(-60) },
    { id: 'cmd-5', device_id: 'gw-1-m1', kind: 'set_property', args: [{ name: 'ct_ratio', value: '40' }], outcome: 'mismatch', created_at: ago(60 * 8), expires_at: ago(-60), },
    { id: 'cmd-6', device_id: 'toy-2', kind: 'set_property', args: [{ name: 'volume', value: '35' }], outcome: 'queued', created_at: ago(90), expires_at: ago(-60 * 22) },
  ]

  data.sessions.set('toy-1', [
    { id: 's-1', device_id: 'toy-1', agent_name: tx('故事熊', 'Story Bear'), started_at: ago(12), turn_count: 3, summary: tx('问为什么月亮会跟着走，然后要听恐龙故事。', 'Asked why the moon follows us, then wanted a dinosaur story.') },
    { id: 's-2', device_id: 'toy-1', agent_name: tx('故事熊', 'Story Bear'), started_at: ago(60 * 20), turn_count: 2, summary: tx('睡前聊天，调小了音量。', 'Bedtime chat; turned the volume down.') },
  ])
  data.sessions.set('learn-1', [
    { id: 's-3', device_id: 'learn-1', agent_name: tx('自然老师', 'Nature Teacher'), started_at: ago(30), turn_count: 2, summary: tx('拍了一片银杏叶，追问它为什么变黄。', 'Photographed a ginkgo leaf and asked why it turns yellow.') },
  ])
  const msg = (id: string, role: ChatMessage['role'], text: string, minutes: number, tool_name?: string): ChatMessage => ({ id, role, text, tool_name, created_at: ago(minutes) })
  data.messages.set('s-1', [
    msg('m1', 'user', tx('月亮为什么一直跟着我？', 'Why does the moon keep following me?'), 12),
    msg('m2', 'assistant', tx('因为月亮离我们特别特别远。你走几步，看它的方向几乎没变，就像它在跟着你。', 'Because the moon is very, very far away. A few steps hardly change where you see it, so it seems to come along.'), 12),
    msg('m3', 'user', tx('那我要听恐龙的故事。', 'Now I want a dinosaur story.'), 11),
    msg('m4', 'assistant', tx('好呀！从前有一只很怕打喷嚏的小三角龙……', 'Sure! There was once a little triceratops who was afraid of sneezing…'), 11),
    msg('m5', 'user', tx('小声一点。', 'Quieter, please.'), 10),
    msg('m6', 'tool', 'volume: 40', 10, 'self.audio_speaker.set_volume'),
    msg('m7', 'assistant', tx('好，我们小声讲。', 'Okay, in a small voice.'), 10),
  ])
  data.messages.set('s-2', [
    msg('m8', 'user', tx('晚安。', 'Good night.'), 1200),
    msg('m9', 'assistant', tx('晚安，做个好梦。', 'Good night, sweet dreams.'), 1200),
  ])
  data.messages.set('s-3', [
    msg('m10', 'tool', tx('照片：银杏叶', 'Photo: ginkgo leaf'), 30, 'capture'),
    msg('m11', 'assistant', tx('这是一片银杏叶，像一把小扇子。', 'This is a ginkgo leaf, shaped like a little fan.'), 30),
    msg('m12', 'user', tx('它为什么是黄色的？', 'Why is it yellow?'), 29),
    msg('m13', 'assistant', tx('秋天叶子里的绿色先退掉了，藏着的黄色就露出来了。', 'In autumn the green fades first, and the yellow that was hiding shows through.'), 29),
  ])

  const items: [string, string, string, string, string, string, string, number][] = [
    ['银杏叶', 'Ginkgo leaf', '植物', 'Plants', '扇子形的叶子，秋天变黄。', 'A fan-shaped leaf that turns yellow in autumn.', 'ginkgo', 48],
    ['七星瓢虫', 'Seven-spot ladybird', '昆虫', 'Insects', '背上有七个黑点，爱吃蚜虫。', 'Seven black spots; it eats aphids.', 'ladybird', 8],
    ['松果', 'Pine cone', '植物', 'Plants', '天干时张开，下雨时合上。', 'Opens when dry and closes when wet.', 'pine cone', 28],
    ['蜗牛', 'Snail', '动物', 'Animals', '背着自己的房子慢慢走。', 'Carries its house wherever it goes.', 'snail', 34],
    ['消防车', 'Fire engine', '交通工具', 'Vehicles', '车上有云梯和水炮。', 'Has a ladder and a water cannon.', 'fire engine', 0],
    ['蒲公英', 'Dandelion', '植物', 'Plants', '种子带着小伞随风飞。', 'Its seeds fly on tiny parachutes.', 'dandelion', 55],
    ['鹅卵石', 'Pebble', '自然', 'Nature', '被河水磨得圆圆的。', 'Rounded by the river.', 'pebble', 210],
    ['蓝色的瓶盖', 'Blue bottle cap', '日常物品', 'Everyday things', '塑料做的，记得分类回收。', 'Made of plastic; recycle it.', 'cap', 200],
  ]
  data.learning.set('learn-1', items.map(([zh, en, czh, cen, dzh, den, word, hue], i) => ({ id: `li-${i}`, device_id: 'learn-1', title: tx(zh, en), category: tx(czh, cen), description: tx(dzh, den), foreign_word: word, hue, created_at: ago(30 + i * 60 * 11) })))

  return finish(data)
}

function industrialTenant(): TenantData {
  const data = empty(
    { id: 'ten-2', name: tx('演示租户·仅工业', 'Demo tenant, industrial only'), slug: 'demo-industrial', status: 'active', timezone: 'Asia/Shanghai', default_locale: 'zh-CN' },
    { name: tx('小伴工业', 'Xiaoban Industrial'), logo_url: null, primary_color: '#0f766e', secondary_color: '#b45309' },
  )
  data.products = industrialProducts('i-')
  data.categories = industrialCategories()
  data.groups = industrialGroups()
  for (let n = 1; n <= 6; n++) site(data, 'i-', n, tx(`水厂网关 ${n}`, `Waterworks gateway ${n}`), n % 2 ? 'grp-b1' : 'grp-south', n !== 4, 3)
  screenSites(data, 'i-')
  return finish(data)
}

export function seed(): TenantData[] {
  const blank = empty(
    { id: 'ten-3', name: tx('演示租户·刚开通', 'Demo tenant, brand new'), slug: 'demo-new', status: 'active', timezone: 'Asia/Shanghai', default_locale: 'zh-CN' },
    { name: '小伴', logo_url: null, primary_color: '#2563eb', secondary_color: '#6d4ae0' },
  )
  return [mainTenant(), industrialTenant(), blank]
}
