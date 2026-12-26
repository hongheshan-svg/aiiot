import { fileURLToPath, URL } from 'node:url'
import vue from '@vitejs/plugin-vue'
import { defineConfig, loadEnv, type Plugin } from 'vite'

/**
 * The console is embedded in the Go binary and served under a sub-path. Built
 * assets are referenced relatively and resolve against `<base href>`, so the
 * sub-path lives in one place: AIIOT_BASE_PATH at build time (default /admin/),
 * or the server rewriting that one tag when it serves index.html.
 */
function baseHref(path: string): Plugin {
  return {
    name: 'aiiot-base-href',
    transformIndexHtml: (html) => html.replace('__BASE_PATH__', path),
  }
}

export default defineConfig(({ command, mode }) => {
  const env = loadEnv(mode, process.cwd(), ['AIIOT_', 'VITE_'])
  const raw = env.AIIOT_BASE_PATH || '/admin/'
  const basePath = `/${raw.replace(/^\/+|\/+$/g, '')}/`.replace('//', '/')
  // Where `/api` goes while developing or previewing against a real server.
  const proxy = { '/api': { target: env.AIIOT_API_PROXY || 'http://127.0.0.1:8080' } }
  return {
    base: command === 'build' ? './' : basePath,
    plugins: [vue(), baseHref(basePath)],
    resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
    build: { chunkSizeWarningLimit: 1200 },
    server: { port: 5180, strictPort: true, proxy },
    preview: { port: 5180, strictPort: true, proxy },
    test: { environment: 'node', include: ['tests/**/*.test.ts'], testTimeout: 20_000 },
  }
})
