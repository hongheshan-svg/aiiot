// Console accounts of the demo and what each may do, as the server decides it.
import type { Account } from '../admin'
import type { AdminUser, Role } from '../types'

const viewing = ['brand.read', 'product.read', 'device.read', 'alarm.read', 'group.read', 'firmware.read', 'agent.read', 'usage.read']
const running = ['product.manage', 'device.manage', 'device.control', 'device.debug', 'alarm.manage', 'group.manage', 'firmware.manage', 'agent.manage', 'app_user.read', 'app_user.manage']
const owning = ['account.read', 'account.manage', 'brand.manage', 'credential.read', 'credential.manage', 'audit.read', 'app_user.erase', 'device.reset', 'device.delete']

const byRole: Record<Role, string[]> = {
  viewer: viewing,
  operator: [...viewing, ...running],
  tenant_admin: [...viewing, ...running, ...owning],
  platform_admin: [...viewing, ...running, ...owning, 'tenant.read', 'tenant.manage', 'platform_service.manage'],
}

export const permissionsOf = (role: Role, grants: string[]): string[] => [...new Set([...byRole[role], ...grants])].sort()

export function accountOf(user: AdminUser, createdAt: string): Account {
  return {
    id: user.id, tenant_id: user.tenant_id, username: user.username, email: user.email, role: user.role, status: 'active',
    last_login_at: createdAt, created_at: createdAt, grants: [], permissions: permissionsOf(user.role, []),
  }
}
