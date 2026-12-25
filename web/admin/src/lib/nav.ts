// The console's menu. `built: false` leads to the "not built yet" page.
import type { AdminUser, TenantContext } from '@/api/types'

export interface NavItem {
  id: string
  icon: string
  built: boolean
  visible?: (context: TenantContext, user: AdminUser) => boolean
}

export interface NavGroup {
  id: string
  items: NavItem[]
}

const hasVoice = (c: TenantContext) => c.capabilities.includes('voice')

export const navigation: NavGroup[] = [
  { id: 'home', items: [{ id: 'overview', icon: 'home', built: true }] },
  {
    id: 'devices',
    items: [
      { id: 'devices', icon: 'chip', built: true },
      { id: 'products', icon: 'grid', built: true },
      { id: 'firmware', icon: 'power', built: false, visible: (c) => c.capabilities.includes('ota') },
      { id: 'alarms', icon: 'bell', built: false },
    ],
  },
  {
    id: 'interaction',
    items: [
      { id: 'characters', icon: 'sparkle', built: true, visible: hasVoice },
      { id: 'conversations', icon: 'chat', built: false, visible: hasVoice },
      { id: 'app-users', icon: 'user', built: false, visible: (c) => c.provisioning.includes('activation_code') },
    ],
  },
  {
    id: 'settings',
    items: [
      { id: 'brand', icon: 'sun', built: false },
      { id: 'credentials', icon: 'link', built: false },
      { id: 'usage', icon: 'gauge', built: false },
    ],
  },
  {
    id: 'system',
    items: [
      { id: 'admins', icon: 'shield', built: false },
      { id: 'audit', icon: 'file', built: false },
      { id: 'tenants', icon: 'globe', built: false, visible: (_, u) => u.role === 'platform_admin' },
    ],
  },
]

export function visibleNavigation(context: TenantContext, user: AdminUser): NavGroup[] {
  return navigation
    .map((g) => ({ ...g, items: g.items.filter((i) => i.visible?.(context, user) ?? true) }))
    .filter((g) => g.items.length)
}
