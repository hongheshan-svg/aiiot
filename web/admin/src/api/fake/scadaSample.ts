// Screens have no server API. With the real backend they keep running on the
// sample data below, and every screen page says so: nothing drawn there is the
// user's, and nothing sent there reaches a device.
import type { ScadaService } from '@/scada/model/service'
import { createFakeScada } from './scada'
import { seed } from './seed'

export function createSampleScada(): ScadaService {
  const tenants = seed()
  const tenant = tenants[0]!
  const service = createFakeScada(tenants, { tenant: () => tenant.tenant.id })
  const all = tenant.categories.map((c) => c.key)
  // The signed-in tenant's own kinds mean nothing to the sample: show all of it.
  return {
    ...service,
    list: () => service.list(all),
    context: () => service.context(all),
    create: (_categories, kind, name) => service.create(all, kind, name),
  }
}
