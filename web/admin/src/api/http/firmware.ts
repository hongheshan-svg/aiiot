// Firmware on top of the admin API.
import type { FirmwareService } from '../firmware'
import type { HttpClient } from './client'

export function createHttpFirmware(client: HttpClient): FirmwareService {
  const firmware = (id: string) => ({ path: { firmware_id: id } })
  const campaign = (id: string) => ({ path: { campaign_id: id } })
  const device = (id: string) => ({ path: { device_id: id } })
  return {
    list: () => client.all('GET /firmware', {}),
    limits: () => client.request('GET /firmware-limits', {}),
    versions: async () => (await client.request('GET /firmware-versions', {})).items,
    upload(input, control) {
      const form = new FormData()
      for (const [name, value] of Object.entries(input)) {
        if (name === 'file' || value === undefined || value === '') continue
        form.append(name, typeof value === 'object' ? JSON.stringify(value) : String(value))
      }
      // Last, so that the server has read the rest when the file arrives.
      form.append('file', input.file)
      return client.upload('POST /firmware', form, control)
    },
    setNotes: (id, release_notes) => client.request('PATCH /firmware/{firmware_id}', { ...firmware(id), body: { release_notes } }),
    async remove(id) {
      await client.request('DELETE /firmware/{firmware_id}', firmware(id))
    },
    release: (id) => client.request('POST /firmware/{firmware_id}/release', firmware(id)),
    withdraw: (id) => client.request('POST /firmware/{firmware_id}/withdraw', firmware(id)),

    campaigns: () => client.all('GET /firmware-campaigns', {}),
    campaign: (id) => client.request('GET /firmware-campaigns/{campaign_id}', campaign(id)),
    createCampaign: (body, attempt) => client.request('POST /firmware-campaigns', { body, key: attempt }),
    updateCampaign: (id, body) => client.request('PATCH /firmware-campaigns/{campaign_id}', { ...campaign(id), body }),
    act: (id, action) => client.request(`POST /firmware-campaigns/{campaign_id}/${action}`, campaign(id)),
    campaignDevices: (id, { status, cursor }) =>
      client.request('GET /firmware-campaigns/{campaign_id}/devices', { ...campaign(id), query: { status, cursor, limit: 20 } }),

    deviceState: (id) => client.request('GET /devices/{device_id}/firmware', device(id)),
    async upgradeDevice(id, body, attempt) {
      await client.request('POST /devices/{device_id}/firmware/upgrade', { ...device(id), body, key: attempt })
    },
    async cancelDevice(id) {
      await client.request('POST /devices/{device_id}/firmware/cancel', device(id))
    },
  }
}
