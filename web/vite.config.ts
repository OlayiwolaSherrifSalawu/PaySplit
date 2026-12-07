import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    // Build straight into the Go package that embeds it (backend/internal/platform/webui).
    outDir: '../backend/internal/platform/webui/dist',
    emptyOutDir: true,
  },
  server: {
    // In dev, Vite serves the UI on :5173 and forwards API calls to the Go
    // server on :8080 — so the browser still sees a single origin.
    proxy: {
      '/api': 'http://localhost:8080',
      '/healthz': 'http://localhost:8080',
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
  },
})
