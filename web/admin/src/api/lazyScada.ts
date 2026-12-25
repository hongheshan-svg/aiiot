import type { ScadaService } from '@/scada/model/service'

/** Every method of the service is asynchronous, so loading it can wait for the first call. */
export function lazyScada(load: () => Promise<ScadaService>): ScadaService {
  let loading: Promise<ScadaService> | undefined
  return new Proxy({} as ScadaService, {
    get:
      (_target, name: keyof ScadaService) =>
      async (...args: unknown[]) => {
        const service = await (loading ??= load())
        return (service[name] as (...a: unknown[]) => unknown)(...args)
      },
  })
}
