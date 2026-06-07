import { defineConfig } from 'vite'
import { svelte, vitePreprocess } from '@sveltejs/vite-plugin-svelte'
import path from 'path'

export default defineConfig({
  plugins: [svelte({ preprocess: vitePreprocess() })],
  resolve: {
    alias: {
      '$wails': path.resolve(__dirname, 'wailsjs'),
    },
  },
  build: {
    outDir: 'dist',
  },
})
