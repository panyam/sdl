import { copyFileSync, mkdirSync } from 'node:fs'
import { createRequire } from 'node:module'
import { join } from 'node:path'
import { defineConfig } from 'vite'

const require = createRequire(import.meta.url)

export default defineConfig({
  server: {
    port: 3000,
  },
  build: {
    outDir: '../dist',
    emptyOutDir: false,  // Don't delete wasm files
    sourcemap: true,
    manifest: true,       // Generate .vite/manifest.json for server-side asset lookup
  },
  plugins: [{
    // The simulation's worker script ships with tsappkit and must match its client code (#53).
    name: 'wasmhost-worker',
    writeBundle(opts) {
      const dir = join(opts.dir ?? '../dist', 'wasmhost')
      mkdirSync(dir, { recursive: true })
      copyFileSync(require.resolve('@panyam/tsappkit/wasmhost/worker.js'), join(dir, 'worker.js'))
    },
  }],
})
