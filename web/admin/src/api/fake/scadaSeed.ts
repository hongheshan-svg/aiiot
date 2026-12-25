// The demo screens, built from the same parts a user has.
import { createNode, emptyDocument } from '@/scada/model/document'
import { symbolOf } from '@/scada/symbols/library'
import type { LinkKind, PropValue, RoleDef, Screen, ScreenDocument, ScreenNode, WriteBinding } from '@/scada/model/types'
import { ago, type TenantData } from './seed'
import { tx } from './text'

/** Text stays bilingual until it leaves the fake backend. */
type Props = Record<string, PropValue>

function builder(doc: ScreenDocument) {
  let n = 0
  return {
    add(symbol: string, x: number, y: number, props: Props = {}, extra: Partial<ScreenNode> = {}): ScreenNode {
      const def = symbolOf(symbol)!
      const node = createNode(def, { x, y }, 'main', { id: `n${++n}`, ...extra })
      Object.assign(node.props, props)
      doc.nodes.push(node)
      return node
    },
    link(kind: LinkKind, from: [ScreenNode, string], to: [ScreenNode, string], flow?: [string, string]) {
      doc.links.push({
        id: `l${++n}`, kind, layer: 'main', from: { node: from[0].id, port: from[1] }, to: { node: to[0].id, port: to[1] },
        vertices: [], flow: flow ? { role: flow[0], property: flow[1] } : null,
      })
    },
  }
}

const reads = (role: string, map: Record<string, string>) => ({
  inputs: Object.fromEntries(Object.entries(map).map(([input, property]) => [input, { role, property }])),
})
const writes = (action: string, role: string, property: string, offline: WriteBinding['offline'] = 'refuse') => ({
  actions: { [action]: { role, property, offline, queueMinutes: 30 } },
})

function switchRoom(prefix: string): ScreenDocument {
  const doc = emptyDocument('mimic')
  const role = (id: string, zh: string, en: string, product: string): RoleDef => ({ id, label: tx(zh, en), product: `${prefix}${product}` })
  doc.roles = [
    role('incoming', '进线电表', 'Incoming meter', 'meter-m3'),
    role('feeder1', '出线 1', 'Feeder 1', 'meter-m3'),
    role('feeder2', '出线 2', 'Feeder 2', 'meter-m3'),
    role('feeder3', '出线 3', 'Feeder 3', 'meter-m3'),
    role('climate', '室内温湿度', 'Room climate', 'sensor-t2'),
  ]
  const b = builder(doc)
  b.add('text', 40, 24, { text: tx('低压配电室单线图', 'Low-voltage switch room'), size: 24 }, { width: 420 })
  const transformer = b.add('transformer', 200, 76, { label: tx('1# 变压器', 'Transformer 1') }, reads('incoming', { energised: 'voltage_a' }))
  const main = b.add('breaker', 210, 204, { label: tx('进线断路器', 'Main breaker') }, { ...reads('incoming', { closed: 'relay' }), ...writes('toggle', 'incoming', 'relay') })
  const bus = b.add('busbar', 80, 330, { label: tx('400 V 母线', '400 V busbar') }, { width: 800, ...reads('incoming', { energised: 'relay' }) })
  b.add('meter', 362, 190, { label: tx('进线', 'Incoming') }, reads('incoming', { voltage: 'voltage_a', current: 'current_a', power: 'active_power' }))
  b.link('wire', [transformer, 'bottom'], [main, 'top'], ['incoming', 'voltage_a'])
  b.link('wire', [main, 'bottom'], [bus, 't2'], ['incoming', 'relay'])
  const loads = [tx('照明', 'Lighting'), tx('空调机组', 'Air handling'), tx('空压机', 'Compressor')]
  loads.forEach((name, i) => {
    const id = `feeder${i + 1}`
    const tap = ['b2', 'b4', 'b7'][i]!
    const x = [210, 410, 710][i]!
    const breaker = b.add('breaker', x, 388, { label: `QF${i + 1}` }, { ...reads(id, { closed: 'relay' }), ...writes('toggle', id, 'relay', i === 2 ? 'queue' : 'refuse') })
    const meter = b.add('meter', x - 40, 496, {}, reads(id, { voltage: 'voltage_a', current: 'current_a', power: 'active_power' }))
    const load = b.add('motor', x - 15, 622, { label: name }, reads(id, { running: 'relay' }))
    b.link('wire', [bus, tap], [breaker, 'top'], ['incoming', 'relay'])
    b.link('wire', [breaker, 'bottom'], [meter, 'top'], [id, 'relay'])
    b.link('wire', [meter, 'bottom'], [load, 'top'], [id, 'relay'])
  })
  b.add('sensor', 940, 80, { label: tx('室温', 'Room temperature'), code: 'TT', unit: '℃' }, reads('climate', { value: 'temperature' }))
  b.add('sensor', 1060, 80, { label: tx('湿度', 'Humidity'), code: 'HT', unit: '%' }, reads('climate', { value: 'humidity' }))
  b.add('alarms', 900, 190, { title: tx('本室告警', 'Alarms in this room') }, { width: 280, height: 200 })
  b.add('trend', 900, 420, { title: tx('有功功率', 'Active power') }, {
    width: 280, height: 220,
    inputs: { a: { role: 'feeder1', property: 'active_power' }, b: { role: 'feeder2', property: 'active_power' }, c: { role: 'feeder3', property: 'active_power' } },
  })
  return doc
}

function pumpStation(prefix: string): ScreenDocument {
  const doc = emptyDocument('mimic')
  const role = (id: string, zh: string, en: string, product: string): RoleDef => ({ id, label: tx(zh, en), product: `${prefix}${product}` })
  doc.roles = [
    role('pump1', '1 号泵', 'Pump 1', 'pump-p1'),
    role('pump2', '2 号泵', 'Pump 2', 'pump-p1'),
    role('tank', '清水池液位计', 'Tank level', 'level-l1'),
    role('inlet', '进水阀', 'Inlet valve', 'valve-v1'),
    role('power', '总电表', 'Station meter', 'meter-m3'),
    role('climate', '泵房温湿度', 'Pump house climate', 'sensor-t2'),
  ]
  const b = builder(doc)
  b.add('text', 40, 24, { text: tx('加压泵站工艺图', 'Booster pumping station'), size: 24 }, { width: 420 })
  b.add('text', 40, 198, { text: tx('市政来水', 'Mains water'), size: 14 }, { width: 100 })
  const inlet = b.add('valve', 140, 148, { label: tx('进水阀', 'Inlet') }, { ...reads('inlet', { open: 'opened' }), ...writes('toggle', 'inlet', 'opened') })
  const tank = b.add('tank', 280, 130, { label: tx('清水池', 'Clear water tank') }, { width: 140, height: 190, ...reads('tank', { level: 'level' }) })
  const stub = b.add('pipe', 40, 179, {}, { width: 60, ...reads('inlet', { flow: 'opened' }) })
  b.link('pipe', [stub, 'right'], [inlet, 'left'], ['inlet', 'opened'])
  b.link('pipe', [inlet, 'right'], [tank, 'left'], ['inlet', 'opened'])
  const header = b.add('pipe', 790, 328, { }, { width: 90, ...reads('pump1', { flow: 'running' }) })
  for (const [i, y] of [[1, 250], [2, 420]] as const) {
    const id = `pump${i}`
    const pump = b.add('pump', 530, y, { label: tx(`${i} 号泵`, `Pump ${i}`) }, {
      ...reads(id, { running: 'running', fault: 'fault' }), ...writes('toggle', id, 'running', i === 2 ? 'queue' : 'refuse'),
    })
    b.link('pipe', [tank, 'right'], [pump, 'left'], [id, 'running'])
    b.link('pipe', [pump, 'right'], [header, 'left'], [id, 'running'])
    b.add('numeric', 624, y + (i === 1 ? -84 : 66), { label: tx(`${i} 号泵频率设定`, `Pump ${i} frequency`), unit: 'Hz' }, {
      ...reads(id, { value: 'frequency' }), ...writes('set', id, 'frequency'),
    })
  }
  b.add('text', 894, 320, { text: tx('供水管网', 'To the network'), size: 14 }, { width: 130 })
  b.add('gauge', 812, 176, { label: tx('出水压力', 'Outlet pressure'), min: 0, max: 1, unit: 'MPa', decimals: 2 }, reads('pump1', { value: 'pressure' }))
  b.add('switch', 145, 240, { label: tx('进水阀', 'Inlet') }, { ...reads('inlet', { on: 'opened' }), ...writes('toggle', 'inlet', 'opened') })
  b.add('meter', 40, 360, { label: tx('泵站总表', 'Station meter') }, reads('power', { voltage: 'voltage_a', current: 'current_a', power: 'active_power' }))
  b.add('sensor', 40, 500, { label: tx('泵房温度', 'Pump house'), code: 'TT', unit: '℃' }, reads('climate', { value: 'temperature' }))
  b.add('lamp', 180, 505, { label: tx('泵故障', 'Pump fault'), tone: 'alarm' }, reads('pump2', { on: 'fault' }))
  b.add('trend', 280, 576, { title: tx('液位（m）', 'Level (m)') }, { width: 500, height: 136, inputs: { a: { role: 'tank', property: 'level' } } })
  b.add('alarms', 870, 450, { title: tx('本站告警', 'Alarms at this station') }, { width: 300, height: 250 })
  return doc
}

function roomWall(prefix: string): ScreenDocument {
  const doc = emptyDocument('wall')
  doc.roles = switchRoom(prefix).roles
  const b = builder(doc)
  b.add('text', 560, 28, { text: tx('配电运行总览', 'Power distribution overview'), size: 44, align: 'middle' }, { width: 800, height: 64 })
  b.add('image', 40, 24, { source: 'building' }, { width: 120, height: 84 })
  const figure = (x: number, zh: string, en: string, role: string, property: string, unit: string) =>
    b.add('numeric', x, 132, { label: tx(zh, en), unit }, { width: 440, height: 150, ...reads(role, { value: property }) })
  figure(40, '进线有功功率', 'Incoming active power', 'incoming', 'active_power', 'kW')
  figure(506, '累计电能', 'Total energy', 'incoming', 'energy_total', 'kWh')
  figure(972, '进线电压', 'Incoming voltage', 'incoming', 'voltage_a', 'V')
  figure(1438, '室内温度', 'Room temperature', 'climate', 'temperature', '℃')
  const feeders = (property: string) => ({
    a: { role: 'feeder1', property }, b: { role: 'feeder2', property }, c: { role: 'feeder3', property },
  })
  b.add('trend', 40, 310, { title: tx('各出线功率', 'Power by feeder') }, { width: 1240, height: 420, inputs: feeders('active_power') })
  b.add('trend', 40, 752, { title: tx('各出线电流', 'Current by feeder'), style: 'bar' }, { width: 700, height: 300, inputs: feeders('current_a') })
  b.add('alarms', 1304, 310, { title: tx('未结束告警', 'Open alarms') }, { width: 576, height: 420 })
  for (let i = 0; i < 3; i++) {
    b.add('gauge', 780 + i * 200, 790, { label: tx(`出线 ${i + 1} 电流`, `Feeder ${i + 1} current`), min: 0, max: 100, unit: 'A' }, { width: 180, height: 144, ...reads(`feeder${i + 1}`, { value: 'current_a' }) })
    b.add('lamp', 848 + i * 200, 975, { label: `QF${i + 1}` }, reads(`feeder${i + 1}`, { on: 'relay' }))
  }
  b.add('gauge', 1500, 780, { label: tx('进线负载', 'Incoming load'), min: 0, max: 60, unit: 'kW' }, { width: 300, height: 240, ...reads('incoming', { value: 'active_power' }) })
  return doc
}

function plugFloor(): ScreenDocument {
  const doc = emptyDocument('mimic')
  doc.roles = Array.from({ length: 6 }, (_, i) => ({ id: `plug${i + 1}`, label: tx(`插座 ${i + 1}`, `Plug ${i + 1}`), product: 'plug-p2' }))
  const b = builder(doc)
  b.add('text', 40, 24, { text: tx('办公区插座控制', 'Office smart plugs'), size: 24 }, { width: 420 })
  b.add('image', 1000, 20, { source: 'plug' }, { width: 160, height: 100 })
  doc.roles.forEach((role, i) => {
    const x = 40 + (i % 3) * 250
    const y = 140 + Math.floor(i / 3) * 270
    b.add('numeric', x, y, { label: role.label, unit: 'W', decimals: 0 }, { width: 200, ...reads(role.id, { value: 'power' }) })
    b.add('switch', x, y + 96, { label: tx('通电', 'Power') }, { ...reads(role.id, { on: 'power_on' }), ...writes('toggle', role.id, 'power_on', i % 2 ? 'queue' : 'refuse') })
    b.add('lamp', x + 150, y + 97, {}, reads(role.id, { on: 'power_on' }))
  })
  b.add('trend', 800, 140, { title: tx('功率（W）', 'Power (W)') }, {
    width: 360, height: 260,
    inputs: { a: { role: 'plug1', property: 'power' }, b: { role: 'plug2', property: 'power' }, c: { role: 'plug3', property: 'power' } },
  })
  b.add('alarms', 800, 420, { title: tx('告警', 'Alarms') }, { width: 360, height: 220 })
  return doc
}

function screen(id: string, name: string, categories: string[], document: ScreenDocument, days: number): Screen {
  const at = ago(60 * 24 * days)
  // Not publish(): copying would flatten the bilingual texts before a reader picks a language.
  return { id, name, categories, draft: document, dirty: false, updatedAt: at, versions: [{ number: 1, publishedAt: at, document }], assignments: {} }
}

export function demoScreens(data: TenantData): Screen[] {
  const found: Screen[] = []
  const id = (name: string) => `${data.tenant.id}-${name}`
  const meter = data.products.find((p) => p.key.endsWith('meter-m3'))
  if (meter) {
    const prefix = meter.key.slice(0, -'meter-m3'.length)
    const lines = ['industrial_gateway', 'field_meter']
    const room = screen(id('room'), tx('低压配电室单线图', 'Switch room single-line diagram'), lines, switchRoom(prefix), 12)
    // A published screen with an unpublished change.
    const [title, ...rest] = room.draft.nodes
    room.draft = { ...room.draft, nodes: [{ ...title!, props: { ...title!.props, size: 26 } }, ...rest] }
    room.dirty = true
    room.updatedAt = ago(90)
    found.push(
      room,
      screen(id('station'), tx('加压泵站工艺图', 'Booster pumping station'), lines, pumpStation(prefix), 6),
      screen(id('wall'), tx('配电运行大屏', 'Power distribution wall'), lines, roomWall(prefix), 3),
    )
  }
  if (data.products.some((p) => p.key === 'plug-p2')) {
    found.push(screen(id('plugs'), tx('办公区插座控制', 'Office smart plugs'), ['smart_plug'], plugFloor(), 2))
  }
  return found
}
