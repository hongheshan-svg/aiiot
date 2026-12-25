import { appUsersEntry, charactersEntry, dashboardEntry, devicesEntry, firmwareEntry, productsEntry, screensEntry } from '../menu'
import type { Workspace } from '../types'
import ListCell from './ListCell.vue'

const header = () => import('./Header.vue')

const learning: Workspace = {
  id: 'learning',
  order: 30,
  categories: ['learning_device'],
  icon: 'camera',
  tone: 'purple',
  menu: [
    dashboardEntry,
    devicesEntry('camera'),
    screensEntry,
    productsEntry,
    { id: 'collection', icon: 'bulb' },
    charactersEntry,
    appUsersEntry,
    firmwareEntry,
  ],
  dashboard: () => import('./Dashboard.vue'),
  list: {
    columns: () => [
      { id: 'device', label: 'ws.learning.device', minWidth: 220 },
      { id: 'owner', label: 'ws.learning.list.owner', minWidth: 130, from: 1180 },
      { id: 'today', label: 'ws.learning.list.today', minWidth: 160 },
      { id: 'items', label: 'ws.learning.list.items', minWidth: 110 },
      { id: 'latest', label: 'ws.learning.list.latest', minWidth: 130, from: 1360 },
      { id: 'used', label: 'ws.learning.list.lastUsed', minWidth: 120 },
      { id: 'battery', label: 'ws.learning.list.battery', minWidth: 90 },
    ],
    filters: [
      {
        id: 'bound',
        label: 'ws.learning.list.anyBinding',
        options: ({ t }) => [
          { value: 'yes', label: t('ws.learning.list.bound') },
          { value: 'no', label: t('ws.learning.list.unbound') },
        ],
        toQuery: (v) => ({ bound: v === 'yes' }),
      },
      { id: 'low', label: 'ws.learning.list.lowBattery', toQuery: () => ({ low_battery: true }) },
    ],
    sorts: ['learning_time', 'name', 'last_seen'],
    cell: ListCell,
  },
  header: () => header,
  headline: (m) => [
    { label: 'ws.learning.figures.minutes', value: m.values.learning_minutes ?? 0 },
    { label: 'ws.learning.figures.recognised', value: m.values.recognised_today ?? 0 },
  ],
}

export default learning
