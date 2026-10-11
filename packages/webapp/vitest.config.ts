import react from '@vitejs/plugin-react'
import { playwright } from '@vitest/browser-playwright'
import { defineConfig } from 'vitest/config'

export default defineConfig({
	publicDir: 'src/test/public',
  plugins: [react()],
  optimizeDeps: {
    include: ['leaflet', 'react-dom/client', 'react-hotkeys-hook', 'react-leaflet'],
  },
  resolve: {
    conditions: ['browser'],
  },
  test: {
    browser: {
      enabled: true,
      headless: true,
      instances: [{browser: 'chromium'}],
      provider: playwright(),
    },
    fileParallelism: false,
    hookTimeout: 10_000,
    include: ['src/**/*.browser.test.tsx'],
    setupFiles: ['./src/test/setup.ts'],
    testTimeout: 10_000,
  },
})
