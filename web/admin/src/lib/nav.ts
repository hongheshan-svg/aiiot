// The platform view's menu: what belongs to no product line. A product line's
// menu comes from its module. `built: false` leads to the "not built yet" page.
import type { AdminUser } from '@/api/types'

export interface NavItem {
  id: string
  icon: string
  built: boolean
  visible?: (user: AdminUser) => boolean
}

export interface NavGroup {
  id: string
  items: NavItem[]
}

export const navigation: NavGroup[] = [
  { id: 'home', items: [{ id: 'overview', icon: 'home', built: true }] },
  {
    id: 'hardware',
    items: [
      { id: 'onboarding', icon: 'plus', built: true },
      { id: 'catalog', icon: 'grid', built: true },
      { id: 'search', icon: 'search', built: true },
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
      { id: 'tenants', icon: 'globe', built: false, visible: (u) => u.role === 'platform_admin' },
    ],
  },
]

export function visibleNavigation(user: AdminUser): NavGroup[] {
  return navigation
    .map((g) => ({ ...g, items: g.items.filter((i) => i.visible?.(user) ?? true) }))
    .filter((g) => g.items.length)
}
