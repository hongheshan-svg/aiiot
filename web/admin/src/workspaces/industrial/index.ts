import { alarmsEntry, dashboardEntry, firmwareEntry, productsEntry, screensEntry } from '../menu'
import type { Workspace } from '../types'
import ListCell from './ListCell.vue'

const gateway = () => import('./GatewayHeader.vue')
const instrument = () => import('./InstrumentHeader.vue')

const industrial: Workspace = {
  id: 'industrial',
  order: 20,
  categories: ['industrial_gateway', 'field_meter', 'modbus_meter'],
  fromApi: true,
  traits: (category) => (category === 'industrial_gateway' ? ['gateway'] : []),
  icon: 'gauge',
  tone: 'orange',
  menu: [
    dashboardEntry,
    { id: 'devices', icon: 'share' },
    alarmsEntry,
    screensEntry,
    productsEntry,
    firmwareEntry,
  ],
  dashboard: () => import('./Dashboard.vue'),
  list: {
    tree: true,
    columns: () => [
      { id: 'name', label: 'ws.industrial.list.name', minWidth: 290 },
      { id: 'link', label: 'ws.industrial.list.link', minWidth: 125 },
      { id: 'signal', label: 'ws.industrial.list.signal', minWidth: 100, from: 1180 },
      { id: 'answering', label: 'ws.industrial.list.answering', minWidth: 100 },
      { id: 'alarms', label: 'ws.industrial.list.alarms', minWidth: 110 },
      { id: 'readings', label: 'ws.industrial.list.readings', minWidth: 210 },
    ],
    filters: [
      { id: 'site', label: 'ws.industrial.list.anySite', options: ({ groups }) => groups.map((g) => ({ value: g.id, label: g.name })), toQuery: (v) => ({ group_id: v }) },
      {
        id: 'alarm',
        label: 'ws.industrial.list.anyAlarm',
        options: ({ t }) => ['any', 'critical', 'none'].map((v) => ({ value: v, label: t(`ws.industrial.list.alarm.${v}`) })),
        toQuery: (v) => ({ alarm: v as 'any' }),
      },
      { id: 'silent', label: 'ws.industrial.list.silentOnly', toQuery: () => ({ silent: true }) },
    ],
    sorts: [],
    cell: ListCell,
  },
  header: (category) => (category === 'industrial_gateway' ? gateway : instrument),
  headline: (m) => [
    { label: 'ws.industrial.figures.gateways', value: m.values.gateways_online ?? 0, of: m.values.gateways ?? 0 },
    { label: 'ws.industrial.figures.instruments', value: m.values.instruments_answering ?? 0, of: m.values.instruments ?? 0 },
    { label: 'ws.industrial.figures.alarms', value: m.values.alarms ?? 0, alert: (m.values.alarms_critical ?? 0) > 0 },
  ],
}

export default industrial
