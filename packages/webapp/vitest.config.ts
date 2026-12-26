import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { playwright } from '@vitest/browser-playwright'
import { defineConfig } from 'vitest/config'

export default defineConfig({
  publicDir: '../../node_modules/msw/lib',
  plugins: [react(), tailwindcss()],
  optimizeDeps: {
    include: ['leaflet', 'react-dom/client', 'react-leaflet'],
  },
  resolve: {
    conditions: ['browser'],
  },
  test: {
    projects: [
      {
        extends: false,
        test: {
          name: 'unit',
          environment: 'node',
          include: ['src/**/*.test.{js,ts}'],
        },
      },
      {
        test: {
          name: 'browser',
          browser: {
            enabled: true,
            headless: true,
            viewport: {width: 1000, height: 700},
            instances: [{browser: 'chromium'}],
            provider: playwright({contextOptions: {locale: 'en-GB', timezoneId: 'UTC'}}),
          },
          fileParallelism: false,
          hookTimeout: 10_000,
          include: ['src/**/*.browser.test.tsx'],
          setupFiles: ['./src/test/setup.ts'],
          testTimeout: 10_000,
        },
      },
    ],
  },
})
