import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig({
  plugins: [vue(), tailwindcss()],
  build: {
    outDir: '../backend/embed/dist',
    emptyOutDir: true,
    license: { fileName: 'frontend-licenses.md' },
    // Go skips nested files starting with an underscore, including Vue's shared helper.
    rollupOptions: { output: { chunkFileNames: 'assets/chunk-[name]-[hash].js' } },
  },
  server: {
    proxy: {
      '/api': 'http://localhost:3456',
      '/v1': 'http://localhost:3456',
    },
  },
})
