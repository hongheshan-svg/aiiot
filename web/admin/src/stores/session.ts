import { defineStore } from 'pinia'
import { computed, ref, shallowRef } from 'vue'
import { api } from '@/api'
import { requestContext } from '@/api/context'
import type { AdminUser, Tenant, TenantContext } from '@/api/types'
import { DEFAULT_PRIMARY, DEFAULT_SECONDARY } from '@/theme/brand'
import { brandColors } from '@/theme/useTheme'
import { linePath } from '@/lib/paths'
import { generic, resolveLines } from '@/workspaces/registry'

const TENANT_KEY = 'aiiot.admin.tenant'

export const useSession = defineStore('session', () => {
  const user = shallowRef<AdminUser | null>(null)
  const tenants = shallowRef<Tenant[]>([])
  const context = shallowRef<TenantContext | null>(null)
  const tenantId = ref('')
  /** The sign-in ended by itself: the login page says so. */
  const expired = ref(false)

  const isPlatform = computed(() => user.value?.role === 'platform_admin')

  /** The product lines the tenant in effect has. */
  // Without the figures a tailored list and header are made of, such a line
  // keeps its name and menu and shows the generic ones.
  const lines = computed(() =>
    resolveLines(context.value?.categories ?? []).map((line) =>
      api.features.lineFigures || line.module.fromApi
        ? line
        : { ...line, module: { ...line.module, list: generic.list, header: generic.header } },
    ),
  )
  /** A tenant with one product line lands in it. */
  const home = computed(() => (lines.value.length === 1 ? linePath(lines.value[0]!.id) : '/platform/overview'))

  /** What the signed-in role may do; the server checks again. */
  const can = (code: string): boolean => !!context.value?.permissions.some((p) => p === code || p === '*')

  async function loadContext(): Promise<void> {
    requestContext.tenantId = tenantId.value
    context.value = await api.tenants.context()
    brandColors.value = {
      primary: context.value.brand.primary_color || DEFAULT_PRIMARY,
      secondary: context.value.brand.secondary_color || DEFAULT_SECONDARY,
    }
  }

  async function start(next: AdminUser): Promise<void> {
    user.value = next
    expired.value = false
    tenants.value = next.role === 'platform_admin' ? await api.tenants.list() : []
    const saved = sessionStorage.getItem(TENANT_KEY)
    tenantId.value = next.tenant_id ?? (tenants.value.find((x) => x.id === saved) ?? tenants.value[0])?.id ?? ''
    await loadContext()
  }

  async function login(username: string, password: string): Promise<void> {
    await start((await api.auth.login(username, password)).user)
  }

  /** Keeps a reload from signing the user out. */
  async function restore(): Promise<void> {
    try {
      const kept = await api.auth.restore()
      if (kept) await start(kept.user)
    } catch {
      // Not signed in after all, or the server is away: the login page says more.
      user.value = null
      context.value = null
    }
  }

  async function switchTenant(id: string): Promise<void> {
    tenantId.value = id
    sessionStorage.setItem(TENANT_KEY, id)
    await loadContext()
  }

  /** After the language changes, names that came from the server change too. */
  async function refresh(): Promise<void> {
    if (!user.value) return
    if (isPlatform.value) tenants.value = await api.tenants.list().catch(() => tenants.value)
    await loadContext()
  }

  function clear(): void {
    user.value = null
    context.value = null
    sessionStorage.removeItem(TENANT_KEY)
  }

  function logout(): void {
    // The tokens are forgotten first; a server that cannot be told is no reason to stay.
    void api.auth.logout().catch(() => {})
    clear()
  }

  function expire(): void {
    clear()
    expired.value = true
  }

  return { user, tenants, context, tenantId, expired, isPlatform, lines, home, can, login, logout, expire, restore, switchTenant, refresh }
})
