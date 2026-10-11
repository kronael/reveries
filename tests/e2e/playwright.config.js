import { defineConfig, devices } from '@playwright/test'

const url = process.env.REVERIES_URL || 'http://127.0.0.1:49179'
const baseURL = url.endsWith('/') ? url : `${url}/`
const { REVERIES_USER, REVERIES_PASSWORD } = process.env
const reporters = [['list']]
if (process.env.FORBID_SKIPS === '1') reporters.push(['./no-skips-reporter.mjs'])
else reporters.push(['html', { open: 'never', outputFolder: 'report' }])

export default defineConfig({
  testDir: './specs',
  fullyParallel: false,
  forbidOnly: !!process.env.CI,
  globalTimeout: 4 * 60 * 1000,
  retries: 0,
  timeout: 2 * 60 * 1000,
  workers: 1,
  reporter: reporters,
  use: {
    baseURL,
    ...(REVERIES_USER && {
      httpCredentials: {
        username: REVERIES_USER,
        password: REVERIES_PASSWORD ?? '',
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
