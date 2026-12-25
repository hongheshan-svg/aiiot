/** Every method of the service is asynchronous, so loading it can wait for the first call. */
export function lazyService<T extends object>(load: () => Promise<T>): T {
  let loading: Promise<T> | undefined
  return new Proxy({} as T, {
    get:
      (_target, name) =>
      async (...args: unknown[]) => {
        const service = await (loading ??= load())
        return (service[name as keyof T] as (...a: unknown[]) => unknown)(...args)
      },
  })
}
