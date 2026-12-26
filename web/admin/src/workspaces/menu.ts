// Entries several lines share.
import type { MenuEntry } from './types'

export const dashboardEntry: MenuEntry = { id: 'dashboard', icon: 'home' }
export const devicesEntry = (icon = 'chip'): MenuEntry => ({ id: 'devices', icon })
export const productsEntry: MenuEntry = { id: 'products', icon: 'grid' }
/** Screens bind to thing-model values, so any line that reports them has them. */
export const screensEntry: MenuEntry = {
  id: 'screens',
  icon: 'monitor',
  page: () => import('@/scada/pages/ScreenList.vue'),
  visible: (l) => l.capabilities.includes('telemetry'),
}
export const alarmsEntry: MenuEntry = {
  id: 'alarms',
  icon: 'bell',
  page: () => import('@/views/alarms/LineAlarms.vue'),
  visible: (l) => l.capabilities.includes('telemetry'),
}
export const firmwareEntry: MenuEntry = {
  id: 'firmware',
  icon: 'power',
  permission: 'firmware.read',
  page: () => import('@/views/firmware/FirmwarePage.vue'),
  visible: (l) => l.capabilities.includes('ota'),
}
export const appUsersEntry: MenuEntry = {
  id: 'app-users',
  icon: 'user',
  permission: 'app_user.read',
  page: () => import('@/views/admin/AppUsers.vue'),
  visible: (l) => l.provisioning.includes('activation_code'),
}
export const conversationsEntry: MenuEntry = { id: 'conversations', icon: 'chat', page: () => import('@/views/admin/Conversations.vue') }
export const charactersEntry: MenuEntry = {
  id: 'characters',
  icon: 'sparkle',
  permission: 'agent.read',
  page: () => import('@/views/characters/CharactersPage.vue'),
  visible: (l) => l.capabilities.includes('voice'),
}
