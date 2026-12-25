// The admin API (/api/admin/v1) does not exist yet. This keeps the seam
// compiling: implement the methods here and the views need no change.
import { ApiError, type Services } from '../services'

function todo(): Promise<never> {
  return Promise.reject(new ApiError(501, 'server.not_implemented'))
}

function stub<T extends object>(): T {
  return new Proxy({} as T, { get: () => todo })
}

export function createHttpServices(): Services {
  return {
    auth: stub(),
    tenants: stub(),
    lines: stub(),
    alarms: stub(),
    catalog: stub(),
    devices: stub(),
    products: stub(),
    agents: stub(),
    scada: stub(),
  }
}
