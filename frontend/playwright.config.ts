import { defineConfig, devices } from '@playwright/test'

export default defineConfig({
  testDir: './e2e',
  timeout: 30_000,
  expect: { timeout: 5_000 },
  outputDir: './test-results/rpa-assistant',
  use: {
    baseURL: 'http://127.0.0.1:5279',
    trace: 'retain-on-failure',
  },
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
  ],
  webServer: {
    command: 'cross-env FRONTEND_PORT=5279 npm run dev:raw',
    url: 'http://127.0.0.1:5279',
    reuseExistingServer: false,
    timeout: 120_000,
  },
})
