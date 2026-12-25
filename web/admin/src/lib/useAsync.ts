import { ref, shallowRef, watch, type Ref, type WatchSource } from 'vue'

export interface AsyncData<T> {
  data: Ref<T | undefined>
  loading: Ref<boolean>
  error: Ref<unknown>
  reload: () => Promise<void>
  /** Reads again without saying so: a failure leaves what is there. */
  refresh: () => Promise<void>
}

/** Loads on creation and whenever `sources` change; late answers are dropped. */
export function useAsync<T>(load: () => Promise<T>, sources: WatchSource[] = []): AsyncData<T> {
  const data = shallowRef<T>()
  const loading = ref(true)
  const error = shallowRef<unknown>(null)
  let latest = 0

  async function reload(): Promise<void> {
    const request = ++latest
    loading.value = true
    error.value = null
    try {
      const result = await load()
      if (request === latest) data.value = result
    } catch (e) {
      if (request === latest) error.value = e
    } finally {
      if (request === latest) loading.value = false
    }
  }

  async function refresh(): Promise<void> {
    if (loading.value) return
    const request = latest
    try {
      const result = await load()
      if (request !== latest) return
      data.value = result
      error.value = null
    } catch {
      // Kept as it was.
    }
  }

  if (sources.length) watch(sources, () => void reload())
  void reload()
  return { data, loading, error, reload, refresh }
}
