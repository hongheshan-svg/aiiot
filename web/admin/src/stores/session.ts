import { defineStore } from 'pinia'
import { computed, ref, shallowRef } from 'vue'
import { api } from '@/api'
import { requestContext } from '@/api/context'
import type { AdminUser, Tenant, TenantContext } from '@/api/types'
import { brandColors } from '@/theme/useTheme'

const STORAGE_KEY = 'aiiot.admin.session'

export const useSession = defineStore('session', () => {
  const user = shallowRef<AdminUser | null>(null)
  const tenants = shallowRef<Tenant[]>([])
  const context = shallowRef<TenantContext | null>(null)
  const tenantId = ref('')

  const isPlatform = computed(() => user.value?.role === 'platform_admin')

  function save(): void {
    sessionStorage.setItem(STORAGE_KEY, JSON.stringify({ user: user.value, tenantId: tenantId.value }))
  }

  async function loadContext(): Promise<void> {
    requestContext.tenantId = tenantId.value
    context.value = await api.tenants.context()
    brandColors.value = {
      primary: context.value.brand.primary_color,
      secondary: context.value.brand.secondary_color,
    }
  }

  async function start(next: AdminUser, tenant?: string): Promise<void> {
    user.value = next
    tenantId.value = next.tenant_id ?? tenant ?? 'ten-1'
    requestContext.tenantId = tenantId.value
    tenants.value = next.role === 'platform_admin' ? await api.tenants.list().catch(() => []) : []
    await loadContext()
    save()
  }

  async function login(username: string, password: string): Promise<void> {
    await start((await api.auth.login(username, password)).user)
  }

  /** Keeps a reload from signing the reviewer out. */
  async function restore(): Promise<void> {
    try {
      const saved = JSON.parse(sessionStorage.getItem(STORAGE_KEY) ?? 'null')
      if (saved?.user) await start(saved.user, saved.tenantId)
    } catch {
      logout()
    }
  }

  async function switchTenant(id: string): Promise<void> {
    tenantId.value = id
    await loadContext()
    save()
  }

  /** After the language changes, names that came from the server change too. */
  async function refresh(): Promise<void> {
    if (!user.value) return
    if (isPlatform.value) tenants.value = await api.tenants.list().catch(() => tenants.value)
    await loadContext()
  }

  function logout(): void {
    void api.auth.logout()
    user.value = null
    context.value = null
    sessionStorage.removeItem(STORAGE_KEY)
  }

  return { user, tenants, context, tenantId, isPlatform, login, logout, restore, switchTenant, refresh }
})
