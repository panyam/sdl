import { copyFileSync, mkdirSync } from 'node:fs'
import { join } from 'node:path'
import { defineConfig } from 'vite'

// The `<sdl>` element's bundle (#133): dist/embed/sdl-embed.{js,css}, beside the
// wasm files that `make wasmbin` and the main build write to dist/.
export default defineConfig({
  define: {
    'process.env.NODE_ENV': JSON.stringify('production'),
  },
  build: {
    outDir: '../dist/embed',
    emptyOutDir: true,
    sourcemap: true,
    lib: {
      entry: 'src/embed/index.ts',
      formats: ['es'],
      fileName: () => 'sdl-embed.js',
      cssFileName: 'sdl-embed',
    },
  },
  plugins: [{
    // A static page with two blocks, for dashcheck and for trying the bundle by hand.
    name: 'embed-demo',
    writeBundle(opts) {
      const dir = opts.dir ?? '../dist/embed'
      mkdirSync(dir, { recursive: true })
      copyFileSync('embed/demo.html', join(dir, 'demo.html'))
    },
  }],
})
