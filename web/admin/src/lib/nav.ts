// The platform view's menu: what belongs to no product line. A product line's
// menu comes from its module.
export interface NavItem {
  id: string
  icon: string
  /** Offered only with this permission; the server checks again. */
  permission?: string
}

export interface NavGroup {
  id: string
  items: NavItem[]
}

export const navigation: NavGroup[] = [
  { id: 'home', items: [{ id: 'overview', icon: 'home' }] },
  {
    id: 'hardware',
    items: [
      { id: 'onboarding', icon: 'plus' },
      { id: 'catalog', icon: 'grid' },
      { id: 'categories', icon: 'bulb', permission: 'product.read' },
      { id: 'search', icon: 'search' },
    ],
  },
  {
    id: 'users',
    items: [
      { id: 'app-users', icon: 'user', permission: 'app_user.read' },
      // Without the grant the page says what it is and who can give it.
      { id: 'conversations', icon: 'chat' },
    ],
  },
  {
    id: 'settings',
    items: [
      { id: 'agents', icon: 'sparkle', permission: 'agent.read' },
      { id: 'brand', icon: 'sun', permission: 'brand.read' },
      { id: 'credentials', icon: 'link', permission: 'credential.read' },
      { id: 'usage', icon: 'gauge', permission: 'usage.read' },
    ],
  },
  {
    id: 'system',
    items: [
      { id: 'admins', icon: 'shield', permission: 'account.read' },
      { id: 'audit', icon: 'file', permission: 'audit.read' },
      { id: 'tenants', icon: 'globe', permission: 'tenant.read' },
    ],
  },
]

export function visibleNavigation(can: (permission: string) => boolean): NavGroup[] {
  return navigation
    .map((g) => ({ ...g, items: g.items.filter((i) => !i.permission || can(i.permission)) }))
    .filter((g) => g.items.length)
}
