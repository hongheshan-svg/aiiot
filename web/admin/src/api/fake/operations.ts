// The demo's device and category operations: what the admin API does, on the
// sample data. Loaded when first used.
import { parseCsv } from '@/lib/csv'
import { ApiError, type CategoryService, type DeviceService } from '../services'
import type { ClaimCode, Device, DeviceRemoval, ImportReport, OwnCategory, ClaimState } from '../types'
import type { TenantData } from './seed'
import { ago } from './seed'

export interface OperationsHost {
  data(): TenantData
  /** May the signed-in account do this? */
  can(code: string): boolean
  write<T>(key: string, run: () => T): Promise<T>
  read<T>(key: string, run: () => T): Promise<T>
  newId(prefix: string): string
}

/** Who holds a device: its own binding, or its gateway's. */
export function heldBy(data: TenantData, device: Device): string {
  const holder = device.parent_id ? data.devices.find((d) => d.id === device.parent_id) : device
  return holder?.owner_label ?? ''
}

type DeviceOperations = Pick<DeviceService, 'reset' | 'remove' | 'import' | 'createClaimCode' | 'createClaimCodes' | 'revokeClaimCode'>

/** What became of the claim codes made here; the codes are not kept. */
export const claimCodes = new WeakMap<Device, ClaimState>()

export function createOperations(host: OperationsHost): { devices: DeviceOperations; categories: CategoryService } {
  const need = (code: string) => {
    if (!host.can(code)) throw new ApiError(403, 'admin.permission_denied')
  }
  const find = (id: string) => {
    const found = host.data().devices.find((d) => d.id === id)
    if (!found) throw new ApiError(404, 'device.not_found')
    return found
  }
  const productOf = (d: Device) => host.data().products.find((p) => p.id === d.product_id)!

  function release(device: Device, confirm: string | undefined): DeviceRemoval {
    const t = host.data()
    const held = heldBy(t, device)
    if (held && confirm !== device.device_key) throw new ApiError(409, 'device.bound')
    const commands = t.commands.filter((c) => c.device_id === device.id && c.outcome === 'queued').length
    t.commands = t.commands.filter((c) => c.device_id !== device.id)
    device.owner_label = ''
    return { bindings: held ? 1 : 0, conversations: held ? 2 : 0, messages: held ? 9 : 0, recordings: held ? 4 : 0, commands }
  }

  function claim(device: Device, expires?: number): ClaimCode {
    if (productOf(device).provisioning !== 'pre_registered') throw new ApiError(409, 'product.not_preregistered')
    if (device.parent_id) throw new ApiError(409, 'device.behind_gateway')
    if (device.owner_label) throw new ApiError(409, 'device.already_bound')
    const alphabet = '0123456789ABCDEFGHJKMNPQRSTVWXYZ'
    const text = Array.from(crypto.getRandomValues(new Uint8Array(20)), (b) => alphabet[b % 32]).join('')
    claimCodes.set(device, { state: 'active', expires_at: expires ? ago(-expires / 60) : null })
    return {
      device_id: device.id,
      device_key: device.device_key,
      code: text.match(/.{5}/g)!.join('-'),
      expires_at: expires ? ago(-expires / 60) : null,
    }
  }

  function importDevices(productKey: string, csv: string, dryRun: boolean): ImportReport {
    const t = host.data()
    const [header = [], ...rows] = parseCsv(csv)
    const report: ImportReport = { dry_run: dryRun, total: rows.length, valid: 0, imported: 0, errors: [] }
    const fresh: Device[] = []
    for (const [index, cells] of rows.entries()) {
      const row = Object.fromEntries(header.map((name, i) => [name.trim(), cells[i]?.trim() ?? '']))
      const refuse = (field: string, code: string) => report.errors.push({ row: index + 1, field, code })
      const product = t.products.find((p) => p.key === (row.product_key || productKey))
      const key = row.device_key || row.serial_number?.toLowerCase() || ''
      if (!product) refuse('product_key', 'unknown')
      else if (product.provisioning !== 'pre_registered') refuse('product_key', 'product.not_preregistered')
      else if (!key) refuse('device_key', 'required')
      else if ([...t.devices, ...fresh].some((d) => d.product_id === product.id && d.device_key === key)) refuse('device_key', 'device.already_exists')
      else {
        report.valid++
        fresh.push({
          id: host.newId('dev'), product_id: product.id, device_key: key, serial_number: row.serial_number ?? '',
          name: row.name || key, status: 'inactive', online: false, answering: null, last_seen_at: null, link_encrypted: null,
          firmware_version: '', board_type: '', ip: '', activated_at: null, agent_id: null, language: '',
          parent_id: null, address: '', group_id: row.group_id || null, owner_label: '', child_count: 0,
        })
      }
    }
    if (!dryRun && !report.errors.length) {
      t.devices.unshift(...fresh)
      for (const d of fresh) productOf(d).device_count++
      report.imported = fresh.length
    }
    return report
  }

  const categories = new Map<string, OwnCategory[]>()
  const own = () => {
    const id = host.data().tenant.id
    if (!categories.has(id)) categories.set(id, [])
    return categories.get(id)!
  }
  const category = (id: string) => {
    const found = own().find((c) => c.id === id)
    if (!found) throw new ApiError(404, 'category.not_found')
    return found
  }

  return {
    devices: {
      reset: (id, confirm) =>
        host.write('devices.reset', () => {
          need('device.reset')
          const d = find(id)
          const removed = release(d, confirm)
          Object.assign(d, { status: d.status === 'disabled' ? 'disabled' : 'inactive', online: false, activated_at: null, last_seen_at: null })
          return removed
        }),
      remove: (id, confirm) =>
        host.write('devices.remove', () => {
          need('device.delete')
          const d = find(id)
          if (d.child_count) throw new ApiError(409, 'device.has_devices_behind')
          const removed = release(d, confirm)
          const t = host.data()
          if (d.parent_id) find(d.parent_id).child_count--
          productOf(d).device_count--
          t.devices = t.devices.filter((x) => x.id !== id)
          return removed
        }),
      createClaimCode: (id, expires) =>
        host.write('devices.claim', () => {
          need('device.manage')
          return claim(find(id), expires)
        }),
      createClaimCodes: (ids, expires) =>
        host.write('devices.claims', () => {
          need('device.manage')
          return ids.map((id, i) => {
            try {
              return claim(find(id), expires)
            } catch {
              throw new ApiError(422, 'request.validation_failed', [{ field: `device_ids.${i}`, code: 'not_allowed' }])
            }
          })
        }),
      revokeClaimCode: (id) =>
        host.write('devices.revokeClaim', () => {
          const device = find(id)
          const made = claimCodes.get(device)
          if (made?.state === 'active') claimCodes.set(device, { ...made, state: 'revoked' })
        }),
      import: (request) =>
        host.write('devices.import', () => {
          need('device.manage')
          return importDevices(request.product_key, request.csv, request.dry_run)
        }),
    },
    categories: {
      list: () => host.read('categories.list', () => [...own()]),
      create: (input) =>
        host.write('categories.create', () => {
          need('product.manage')
          if (own().some((c) => c.key === input.key) || host.data().categories.some((c) => c.key === input.key)) {
            throw new ApiError(409, 'category.key_taken')
          }
          const made: OwnCategory = { id: host.newId('cat'), ...input, created_at: ago(0), updated_at: ago(0) }
          own().push(made)
          return made
        }),
      update: (id, input) => host.write('categories.update', () => Object.assign(category(id), input, { updated_at: ago(0) })),
      remove: (id) =>
        host.write('categories.remove', () => {
          need('product.manage')
          const found = category(id)
          if (host.data().products.some((p) => p.category === found.key)) throw new ApiError(409, 'category.in_use')
          own().splice(own().indexOf(found), 1)
        }),
    },
  }
}
