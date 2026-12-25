import { defineAsyncComponent, markRaw, type Component } from 'vue'

type Loader = () => Promise<{ default: Component }>
const loaded = new Map<Loader, Component>()

/** One component per loader, so that reading again does not remount it. */
export function lazy(loader: Loader): Component {
  let found = loaded.get(loader)
  if (!found) loaded.set(loader, (found = markRaw(defineAsyncComponent(loader))))
  return found
}
