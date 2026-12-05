import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import { viteSingleFile } from 'vite-plugin-singlefile'
import { resolve } from 'node:path'

// MCP App bundle: one self-contained HTML file (served as ui://orbiq/player.html), no external requests.
export default defineConfig({
  publicDir: false,
  plugins: [vue(), viteSingleFile({ removeViteModuleLoader: true })],
  build: {
    outDir: resolve(import.meta.dirname, '../internal/webui/widget'),
    emptyOutDir: false,
    target: 'es2022',
    rollupOptions: { input: resolve(import.meta.dirname, 'player.html') },
  },
})
