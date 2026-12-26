import { appUsersEntry, charactersEntry, conversationsEntry, dashboardEntry, devicesEntry, firmwareEntry, productsEntry, screensEntry } from '../menu'
import type { Workspace } from '../types'
import ListCell from './ListCell.vue'

const header = () => import('./Header.vue')

const toys: Workspace = {
  id: 'toys',
  order: 10,
  categories: ['ai_toy'],
  icon: 'sparkle',
  tone: 'blue',
  menu: [
    dashboardEntry,
    devicesEntry('mic'),
    screensEntry,
    productsEntry,
    charactersEntry,
    conversationsEntry,
    appUsersEntry,
    firmwareEntry,
    {
      id: 'wake',
      icon: 'bell',
      permission: 'product.read',
      page: () => import('@/views/wake/WakePage.vue'),
      visible: (l) => l.capabilities.includes('voice'),
    },
  ],
  dashboard: () => import('./Dashboard.vue'),
  list: {
    columns: () => [
      { id: 'toy', label: 'ws.toys.device', minWidth: 210 },
      { id: 'owner', label: 'ws.toys.list.owner', minWidth: 130, from: 1180 },
      { id: 'character', label: 'ws.toys.list.character', minWidth: 110 },
      { id: 'battery', label: 'ws.toys.list.battery', minWidth: 90 },
      { id: 'talked', label: 'ws.toys.list.lastTalk', minWidth: 130 },
      { id: 'firmware', label: 'device.firmware', minWidth: 100, from: 1360 },
      { id: 'state', label: 'ws.toys.list.state', minWidth: 110 },
    ],
    filters: [
      { id: 'agent', label: 'ws.toys.list.anyCharacter', options: ({ agents }) => agents.map((a) => ({ value: a.id, label: a.name })), toQuery: (v) => ({ agent_id: v }) },
      {
        id: 'bound',
        label: 'ws.toys.list.anyBinding',
        options: ({ t }) => [
          { value: 'yes', label: t('ws.toys.list.bound') },
          { value: 'no', label: t('ws.toys.list.unbound') },
        ],
        toQuery: (v) => ({ bound: v === 'yes' }),
      },
      { id: 'firmware', label: 'ws.toys.list.anyFirmware', options: ({ metrics }) => (metrics?.breakdowns.firmware ?? []).map((s) => ({ value: s.id, label: s.label })), toQuery: (v) => ({ firmware: v }) },
      { id: 'low', label: 'ws.toys.list.lowBattery', toQuery: () => ({ low_battery: true }) },
    ],
    sorts: ['last_conversation', 'name', 'last_seen'],
    cell: ListCell,
  },
  header: () => header,
  headline: (m) => [
    { label: 'ws.toys.figures.conversations', value: m.values.conversations_today ?? 0 },
    { label: 'ws.toys.figures.active', value: m.values.active_today ?? 0, of: m.values.total ?? 0 },
  ],
}

export default toys
