// The demo's firmware: a library, campaigns that move on each time they are
// read, and every state an upgrade can be in. Loaded when first used.
import { blockedBy, compareVersions, isRunning, newerReleases } from '@/derive/firmware'
import type { Campaign, Firmware, FirmwareService, Progress, Upgrade, VersionCount } from '../firmware'
import { ApiError } from '../services'
import type { Device, Id } from '../types'
import type { OperationsHost } from './operations'
import { ago, type TenantData } from './seed'

const MAX_SIZE = 64 * 1024 * 1024
/** Devices a running campaign reaches each time somebody looks. */
const STEP = 6
const DONE_DIGEST = 'demo000000000000000000000000000000000000000000000000000000000000'

export interface FirmwareHost extends OperationsHost {
  /** Time one step of an upload takes. */
  delay: number
}

interface State {
  library: Firmware[]
  campaigns: Campaign[]
  records: Upgrade[]
}

export function createFakeFirmware(host: FirmwareHost): FirmwareService {
  const states = new Map<Id, State>()
  const need = (code: string) => {
    if (!host.can(code)) throw new ApiError(403, 'admin.permission_denied')
  }
  const reading = <T>(key: string, run: () => T) => host.read(key, () => (need('firmware.read'), structuredClone(run())))
  const writing = <T>(key: string, run: () => T) => host.write(key, () => (need('firmware.manage'), structuredClone(run())))

  function state(): State {
    const t = host.data()
    let found = states.get(t.tenant.id)
    if (!found) states.set(t.tenant.id, (found = seeded(t, host.newId)))
    return found
  }
  const firmware = (id: Id): Firmware => {
    const f = state().library.find((x) => x.id === id)
    if (!f) throw new ApiError(404, 'firmware.not_found')
    return f
  }
  const campaign = (id: Id): Campaign => {
    const c = state().campaigns.find((x) => x.id === id)
    if (!c) throw new ApiError(404, 'firmware.campaign_not_found')
    return c
  }
  const device = (id: Id): Device => {
    const d = host.data().devices.find((x) => x.id === id)
    if (!d) throw new ApiError(404, 'device.not_found')
    return d
  }
  const invalid = (field: string, code: string, detail: string) =>
    new ApiError(422, 'request.validation_failed', [{ field, code, detail }])
  const wrongStatus = () => new ApiError(409, 'firmware.wrong_status')

  function finish(u: Upgrade, status: Upgrade['status'], error = ''): void {
    u.status = status
    u.error = error
    u.finished_at = ago(0)
  }

  /** One step of one upgrade. Every eighth device fails. */
  function advance(u: Upgrade): void {
    if (u.error === 'insecure_link' || u.error === 'unusable_address') return
    if (u.status === 'pending') {
      u.status = 'offered'
      u.offered_at = ago(0)
      u.attempts = 1
    } else if (u.status === 'offered') {
      u.status = 'downloading'
    } else if (u.status === 'downloading') {
      const d = host.data().devices.find((x) => x.id === u.device_id)
      if (Number(u.id.split('-').at(-1)) % 8 === 0) return finish(u, 'failed', 'no_return_after_restart')
      finish(u, 'succeeded')
      if (d && !u.component) d.firmware_version = u.to_version
    }
  }

  const record = (d: Device, f: Firmware, c: Campaign | null, source: Upgrade['source']): Upgrade => {
    const u: Upgrade = {
      id: host.newId('up'), device_id: d.id, firmware_id: f.id, campaign_id: c?.id ?? null, component: f.component, source,
      from_version: d.firmware_version, to_version: f.version, status: 'pending', force: c?.reinstall ?? false, attempts: 0,
      error: d.link_encrypted === false ? 'insecure_link' : '', requested_at: ago(0), restarted_at: null, offered_at: null, finished_at: null,
    }
    state().records.unshift(u)
    return u
  }

  /** Which devices a campaign is for; the percentage is by a fixed hash. */
  function members(c: Campaign): Device[] {
    const all = host.data().devices.filter((d) => d.product_id === c.firmware.product_id && d.status === 'active' && !d.parent_id)
    const chosen =
      c.target === 'devices' ? all.filter((d) => c.device_ids.includes(d.id))
      : c.target === 'percent' ? all.filter((d) => hash(c.id + d.id) % 100 < c.percent)
      : all
    return chosen.filter((d) => !c.firmware.board_type || d.board_type === c.firmware.board_type)
      .filter((d) => c.reinstall || (compareVersions(c.firmware.version, d.firmware_version) ?? 0) > 0)
  }

  function progress(c: Campaign): Progress {
    const p: Progress = {
      pending: 0, offered: 0, downloading: 0, succeeded: 0, failed: 0, cancelled: 0, tried: 0, unsuccessful: 0,
      unverified: 0, insecure_link: 0, unusable_address: 0, failures: {},
    }
    for (const u of state().records.filter((r) => r.campaign_id === c.id)) {
      if (u.status === 'unverified') p.unverified++
      else p[u.status]++
      if (u.error === 'insecure_link') p.insecure_link++
      else if (u.error === 'unusable_address') p.unusable_address++
      else if (u.status === 'failed') p.failures[u.error] = (p.failures[u.error] ?? 0) + 1
    }
    p.tried = p.succeeded + p.failed
    p.unsuccessful = p.failed
    return p
  }

  function tick(c: Campaign): void {
    if (c.status !== 'running' && c.status !== 'paused') return
    const own = state().records.filter((r) => r.campaign_id === c.id)
    own.filter(isRunning).slice(-STEP * 2).forEach(advance)
    if (c.status !== 'running') return
    const known = new Set(own.map((r) => r.device_id))
    members(c).filter((d) => !known.has(d.id)).slice(0, STEP).forEach((d) => record(d, c.firmware, c, 'campaign'))
    const p = progress(c)
    if (p.tried >= c.failure_minimum && p.unsuccessful * 100 > c.failure_percent * p.tried) {
      c.status = 'paused'
      c.pause_reason = 'failure_rate'
    }
  }
  const view = (c: Campaign): Campaign => ({ ...c, progress: progress(c) })

  return {
    list: () => reading('firmware.list', () => state().library),
    limits: () => reading('firmware.limits', () => ({ max_size: MAX_SIZE })),
    versions: () =>
      reading('firmware.versions', () => {
        const rows = new Map<string, VersionCount>()
        for (const d of host.data().devices) {
          if (d.status !== 'active' || !d.firmware_version) continue
          const key = [d.product_id, d.board_type, d.firmware_version].join('|')
          const row = rows.get(key) ?? { product_id: d.product_id, component: '', board_type: d.board_type, version: d.firmware_version, devices: 0 }
          rows.set(key, { ...row, devices: row.devices + 1 })
        }
        return [...rows.values()]
      }),
    async upload(input, control = {}) {
      need('firmware.manage')
      for (let step = 1; step <= 10; step++) {
        await new Promise((resolve) => setTimeout(resolve, host.delay))
        if (control.signal?.aborted) throw new ApiError(0, 'console.cancelled')
        control.onProgress?.(step / 10)
      }
      return writing('firmware.upload', () => {
        const { file, version, component = '', board_type = '', kind = 'esp' } = input
        if (file.size > MAX_SIZE) throw new ApiError(413, 'firmware.too_large')
        if (!/^\d+(\.\d+)*$/.test(version)) throw invalid('version', 'invalid_format', 'dotted integers such as 2.6.1')
        // The demo cannot read an image: a version in the file name stands for it.
        const inside = /\d+\.\d+\.\d+/.exec(file.name)?.[0]
        if (kind === 'esp' && inside && inside !== version) throw invalid('version', 'not_allowed', `the image says "${inside}"`)
        const same = (f: Firmware) => f.product_id === input.product_id && f.component === component && f.board_type === board_type && f.version === version
        if (state().library.some(same)) throw new ApiError(409, 'firmware.already_exists')
        const made: Firmware = {
          id: host.newId('fw'), product_id: input.product_id, version, component, board_type, kind,
          chip: kind === 'esp' ? input.chip || 'esp32s3' : (input.chip ?? ''), project_name: kind === 'esp' ? input.project_name || 'demo-app' : (input.project_name ?? ''),
          min_version: input.min_version ?? '', size: file.size, sha256: DONE_DIGEST, release_notes: input.release_notes ?? {},
          status: 'draft', released_at: null, created_at: ago(0),
        }
        state().library.unshift(made)
        return made
      })
    },
    setNotes: (id, notes) => writing('firmware.notes', () => Object.assign(firmware(id), { release_notes: notes })),
    remove: (id) =>
      writing('firmware.remove', () => {
        if (firmware(id).status !== 'draft') throw wrongStatus()
        state().library = state().library.filter((f) => f.id !== id)
      }),
    release: (id) =>
      writing('firmware.release', () => {
        const f = firmware(id)
        if (f.status !== 'draft') throw wrongStatus()
        return Object.assign(f, { status: 'released', released_at: ago(0) })
      }),
    withdraw: (id) =>
      writing('firmware.withdraw', () => {
        const f = firmware(id)
        if (f.status !== 'released') throw wrongStatus()
        f.status = 'withdrawn'
        for (const u of state().records) if (u.firmware_id === id && isRunning(u)) finish(u, 'cancelled', 'withdrawn')
        for (const c of state().campaigns) {
          if (c.firmware.id !== id) continue
          c.firmware = { ...f }
          if (c.status !== 'done') Object.assign(c, { status: 'done', pause_reason: 'withdrawn', finished_at: ago(0) })
        }
        return f
      }),

    campaigns: () => reading('firmware.campaigns', () => state().campaigns.map(view)),
    campaign: (id) =>
      reading('firmware.campaign', () => {
        const c = campaign(id)
        tick(c)
        return view(c)
      }),
    createCampaign: (input) =>
      writing('firmware.campaign.create', () => {
        const f = firmware(input.firmware_id)
        if (f.status !== 'released') throw wrongStatus()
        const made: Campaign = {
          id: host.newId('camp'), name: input.name ?? '', firmware: { ...f }, target: input.target, percent: input.percent ?? 0,
          device_ids: input.device_ids ?? [], reinstall: input.reinstall ?? false, restart: input.restart ?? false,
          window_start: input.window_start ?? '', window_end: input.window_end ?? '', timezone: input.timezone || host.data().tenant.timezone,
          failure_percent: input.failure_percent ?? 20, failure_minimum: input.failure_minimum ?? 10,
          status: 'draft', pause_reason: '', started_at: null, finished_at: null, created_at: ago(0),
        }
        state().campaigns.unshift(made)
        return view(made)
      }),
    updateCampaign: (id, patch) => writing('firmware.campaign.update', () => view(Object.assign(campaign(id), patch))),
    act: (id, action) =>
      writing(`firmware.campaign.${action}`, () => {
        const c = campaign(id)
        const from = { start: ['draft'], pause: ['running'], resume: ['paused'], end: ['draft', 'running', 'paused'] }[action]
        if (!from.includes(c.status)) throw wrongStatus()
        if (action === 'end') {
          for (const u of state().records) if (u.campaign_id === id && isRunning(u)) finish(u, 'cancelled', 'campaign_ended')
          Object.assign(c, { status: 'done', finished_at: ago(0) })
        } else {
          c.status = action === 'pause' ? 'paused' : 'running'
          c.pause_reason = ''
          c.started_at ??= ago(0)
        }
        return view(c)
      }),
    campaignDevices: (id, { status, cursor }) =>
      reading('firmware.campaign.devices', () => {
        campaign(id)
        const all = state().records.filter((r) => r.campaign_id === id && (!status || r.status === status))
        const from = Number(cursor ?? 0)
        return { items: all.slice(from, from + 20), next_cursor: from + 20 < all.length ? String(from + 20) : '' }
      }),

    deviceState: (id) =>
      reading('firmware.device', () => {
        const d = device(id)
        const upgrades = state().records.filter((r) => r.device_id === id)
        upgrades.filter((u) => !u.campaign_id).forEach(advance)
        const newest = newerReleases(state().library, d.product_id, '', d.board_type, d.firmware_version)[0]
        const product = host.data().products.find((p) => p.id === d.product_id)!
        return {
          version: d.firmware_version, board_type: d.board_type, components: {}, upgrades: upgrades.slice(0, 50),
          available: newest ? [newest] : [], blocked: blockedBy(d, product, upgrades) ?? '',
        }
      }),
    upgradeDevice: (id, input) =>
      writing('firmware.device.upgrade', () => {
        const d = device(id)
        if (d.status === 'disabled') throw new ApiError(409, 'device.disabled')
        if (d.parent_id) throw new ApiError(409, 'firmware.behind_gateway')
        if (state().records.some((r) => r.device_id === id && isRunning(r))) throw new ApiError(409, 'firmware.upgrade_in_progress')
        const f = input.firmware_id ? firmware(input.firmware_id) : newerReleases(state().library, d.product_id, '', d.board_type, d.firmware_version)[0]
        if (!f) throw new ApiError(409, 'firmware.nothing_to_upgrade')
        if (f.status !== 'released') throw wrongStatus()
        if (f.product_id !== d.product_id) throw new ApiError(409, 'firmware.wrong_device')
        if (!input.reinstall && (compareVersions(f.version, d.firmware_version) ?? 0) <= 0) throw new ApiError(409, 'firmware.not_newer')
        record(d, f, null, 'operator').force = input.reinstall ?? false
      }),
    cancelDevice: (id) =>
      writing('firmware.device.cancel', () => {
        const running = state().records.filter((r) => r.device_id === id && isRunning(r))
        if (!running.length) throw new ApiError(409, 'firmware.nothing_to_upgrade')
        running.forEach((u) => finish(u, 'cancelled', 'cancelled'))
      }),
  }
}

function hash(text: string): number {
  let h = 2166136261
  for (const c of text) h = Math.imul(h ^ c.charCodeAt(0), 16777619)
  return h >>> 0
}

/** A history in every state, on the sample devices of the first toys and lines. */
function seeded(t: TenantData, newId: (prefix: string) => string): State {
  const library = structuredClone(t.firmware)
  const campaigns: Campaign[] = []
  const records: Upgrade[] = []
  const toy = library.find((f) => f.product_id === 'toy' && f.status === 'released')
  if (!toy) return { library, campaigns, records }
  const own = t.devices.filter((d) => d.product_id === 'toy' && d.status === 'active')

  const add = (id: Id, name: string, fw: Firmware, spec: Partial<Campaign>) => {
    campaigns.push({
      id, name, firmware: { ...fw }, target: 'percent', percent: 5, device_ids: [], reinstall: false, restart: false,
      window_start: '', window_end: '', timezone: t.tenant.timezone, failure_percent: 20, failure_minimum: 10,
      status: 'draft', pause_reason: '', started_at: null, finished_at: null, created_at: ago(60 * 24 * 3), ...spec,
    })
  }
  const note = (d: Device, fw: Firmware, campaign: Id, status: Upgrade['status'], error = '', attempts = 1) => {
    records.push({
      id: newId('up'), device_id: d.id, firmware_id: fw.id, campaign_id: campaign, component: '', source: 'campaign',
      from_version: '2.6.1', to_version: fw.version, status, force: false, attempts, error,
      requested_at: ago(60 * 26), restarted_at: null, offered_at: status === 'pending' ? null : ago(60 * 25),
      finished_at: status === 'succeeded' || status === 'failed' || status === 'cancelled' ? ago(60 * 24) : null,
    })
  }
  const run = (from: number, count: number) => own.slice(from, from + count)

  // Somebody's next version that broke devices: paused by itself.
  const beta = library.find((f) => f.id === 'fw-toy-beta')!
  add('camp-paused', t.tenant.default_locale, beta, { name: '2.7.1', status: 'paused', pause_reason: 'failure_rate', started_at: ago(60 * 30) })
  run(20, 8).forEach((d) => note(d, beta, 'camp-paused', 'succeeded'))
  run(28, 3).forEach((d) => note(d, beta, 'camp-paused', 'failed', 'no_return_after_restart', 3))
  run(31, 1).forEach((d) => note(d, beta, 'camp-paused', 'failed', 'not_downloaded', 3))
  run(32, 2).forEach((d) => note(d, beta, 'camp-paused', 'pending', 'insecure_link', 0))
  run(34, 1).forEach((d) => note(d, beta, 'camp-paused', 'pending', 'unusable_address', 0))

  add('camp-running', '2.7.0', toy, { status: 'running', percent: 2, started_at: ago(60 * 2), restart: true, window_start: '02:00', window_end: '05:00' })
  run(40, 6).forEach((d) => note(d, toy, 'camp-running', 'succeeded'))
  run(46, 4).forEach((d) => note(d, toy, 'camp-running', 'downloading'))

  const old = library.find((f) => f.id === 'fw-toy-old')!
  add('camp-done', '2.6.1', old, { status: 'done', target: 'all', percent: 0, started_at: ago(60 * 24 * 50), finished_at: ago(60 * 24 * 43) })
  run(60, 12).forEach((d) => note(d, old, 'camp-done', 'succeeded'))
  run(72, 1).forEach((d) => note(d, old, 'camp-done', 'cancelled', 'campaign_ended'))
  add('camp-draft', '2.7.0 · all', toy, { target: 'all', percent: 0 })

  // The first sample toy has a history; the second waits for an encrypted link.
  note(t.devices.find((d) => d.id === 'toy-1')!, old, 'camp-done', 'succeeded')
  return { library, campaigns, records }
}
