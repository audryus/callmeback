import { defineConfig, devices } from '@playwright/test'

// The whole stack: the real Go binary (with this frontend embedded) on the
// test database, no mocks. `make test-stack` runs it; it needs
// CALLMEBACK_TEST_DATABASE_URL, migrated, and the rest of .env.
const PORT = 8091
const url = `http://localhost:${PORT}`

export default defineConfig({
  testDir: './e2e-stack',
  forbidOnly: !!process.env.CI,
  reporter: process.env.CI ? 'github' : 'list',
  use: { baseURL: url, trace: 'on-first-retry' },
  projects: [{ name: 'desktop', use: { ...devices['Desktop Chrome'] } }],
  webServer: {
    command: 'cd .. && go build -o tmp/callmeback-e2e ./cmd/server && tmp/callmeback-e2e',
    url: `${url}/api/health`,
    reuseExistingServer: false,
    timeout: 120_000,
    env: {
      CALLMEBACK_HTTP_ADDR: `:${PORT}`,
      CALLMEBACK_PUBLIC_URL: url,
      CALLMEBACK_DATABASE_URL: process.env.CALLMEBACK_TEST_DATABASE_URL ?? '',
    },
  },
})
