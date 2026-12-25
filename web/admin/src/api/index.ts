import { createFakeServices } from './fake/services'
import { createHttpServices } from './http'
import type { Services } from './services'

export const backend: 'fake' | 'http' = import.meta.env.VITE_BACKEND === 'http' ? 'http' : 'fake'

export const api: Services = backend === 'http' ? createHttpServices() : createFakeServices()
