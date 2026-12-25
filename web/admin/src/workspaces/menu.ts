// Entries several lines share.
import type { MenuEntry } from './types'

export const dashboardEntry: MenuEntry = { id: 'dashboard', icon: 'home' }
export const devicesEntry = (icon = 'chip'): MenuEntry => ({ id: 'devices', icon })
export const productsEntry: MenuEntry = { id: 'products', icon: 'grid' }
export const firmwareEntry: MenuEntry = { id: 'firmware', icon: 'power', visible: (l) => l.capabilities.includes('ota') }
export const appUsersEntry: MenuEntry = { id: 'app-users', icon: 'user', visible: (l) => l.provisioning.includes('activation_code') }
export const charactersEntry: MenuEntry = {
  id: 'characters',
  icon: 'sparkle',
  page: () => import('@/views/characters/CharacterList.vue'),
  visible: (l) => l.capabilities.includes('voice'),
}
