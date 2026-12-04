import { defineConfig, type Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'
import { writeFileSync } from 'node:fs'
import { resolve } from 'node:path'

const outDir = resolve(import.meta.dirname, '../internal/webui/dist')

// go:embed needs the directory to exist in a fresh checkout; keep the placeholder after emptyOutDir wipes it.
const keepFile = (dir: string): Plugin => ({
  name: 'orbiq-keep',
  apply: 'build',
  closeBundle() {
    writeFileSync(resolve(dir, '.keep'), '')
  },
})

// The daemon accepts only loopback Origins on writes; strip the dev server's Origin when proxying.
const daemon = process.env.ORBIQ_DAEMON ?? 'http://127.0.0.1:7788'

export default defineConfig({
  plugins: [vue(), keepFile(outDir)],
  build: {
    outDir,
    emptyOutDir: true,
    target: 'es2022',
    cssCodeSplit: true,
    assetsInlineLimit: 2048,
    rollupOptions: { input: resolve(import.meta.dirname, 'index.html') },
  },
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: daemon,
        changeOrigin: true,
        configure: (proxy) => proxy.on('proxyReq', (req) => req.removeHeader('origin')),
      },
      '/mcp': { target: daemon, changeOrigin: true },
    },
  },
})
