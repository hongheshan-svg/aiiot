// The console of a kind of hardware nobody has written a module for: everything
// in it follows from the thing model and its presentation hints.
import { lineColumns } from '@/derive/model'
import { alarmsEntry, charactersEntry, dashboardEntry, devicesEntry, appUsersEntry, firmwareEntry, productsEntry, screensEntry } from '../menu'
import type { Workspace } from '../types'
import ListCell from './ListCell.vue'

const header = () => import('./Header.vue')

export const generic: Workspace = {
  id: 'generic',
  order: 1000,
  categories: [],
  fromApi: true,
  icon: 'chip',
  tone: 'slate',
  menu: [dashboardEntry, devicesEntry(), alarmsEntry, screensEntry, productsEntry, charactersEntry, appUsersEntry, firmwareEntry],
  dashboard: () => import('./Dashboard.vue'),
  list: {
    columns: ({ products }) => [
      { id: 'name', label: 'list.name', minWidth: 220 },
      { id: 'presence', label: 'device.presenceLabel', minWidth: 130 },
      ...lineColumns(products).map((p) => ({ id: `p.${p.id}`, label: p.unit ? `${p.name} (${p.unit})` : p.name, literal: true, minWidth: 120 })),
      { id: 'status', label: 'device.statusLabel', minWidth: 100, from: 1180 },
      { id: 'firmware', label: 'device.firmware', minWidth: 90, from: 1500 },
    ],
    filters: [
      {
        id: 'presence',
        label: 'devices.anyPresence',
        options: ({ t }) => [
          { value: 'online', label: t('device.presence.online') },
          { value: 'offline', label: t('device.presence.offline') },
        ],
        toQuery: (v) => ({ online: v === 'online' }),
      },
      {
        id: 'bound',
        label: 'devices.anyBinding',
        options: ({ t }) => [
          { value: 'yes', label: t('device.bound') },
          { value: 'no', label: t('device.unbound') },
        ],
        toQuery: (v) => ({ bound: v === 'yes' }),
      },
      {
        id: 'status',
        label: 'devices.anyStatus',
        options: ({ t }) => ['active', 'inactive', 'disabled'].map((s) => ({ value: s, label: t(`device.status.${s}`) })),
        toQuery: (v) => ({ status: v as 'active' }),
      },
    ],
    sorts: ['name', 'last_seen'],
    cell: ListCell,
  },
  header: () => header,
  headline: (m) => [
    { label: 'ws.generic.figures.online', value: m.values.online ?? 0, of: m.values.total ?? 0 },
    { label: 'ws.generic.figures.products', value: m.values.products ?? 0 },
  ],
}

