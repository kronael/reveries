import { defineConfig, devices } from '@playwright/test'

/**
 * The suite runs against a gallery that is already serving, named by
 * GALLERY_URL. It never starts one itself, so the same suite can check the
 * Go server, the TypeScript server, or a deployed instance.
 */
const url = process.env.GALLERY_URL || 'http://127.0.0.1:49179'
const baseURL = url.endsWith('/') ? url : `${url}/`
const { GALLERY_USER, GALLERY_PASSWORD } = process.env

export default defineConfig({
  testDir: './specs',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0,
  workers: 2,
  reporter: [['list'], ['html', { open: 'never', outputFolder: 'report' }]],
  use: {
    baseURL,
    ...(GALLERY_USER && {
      httpCredentials: {
        username: GALLERY_USER,
        password: GALLERY_PASSWORD ?? '',
        send: 'always',
      },
    }),
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
  ],
})
