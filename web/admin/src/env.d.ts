/// <reference types="vite/client" />

interface ImportMetaEnv {
  /** `fake` (default) or `http`. */
  readonly VITE_BACKEND?: string
  /** Prefix of the admin API, default `/api/admin/v1`. */
  readonly VITE_API_BASE?: string
}
