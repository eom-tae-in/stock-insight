import { defineConfig, devices } from '@playwright/test'

// 먼저 infra/local/compose.yaml로 전체를 띄운다.
export default defineConfig({
  testDir: 'tests',
  forbidOnly: true,
  retries: 0,
  reporter: 'list',
  use: {
    ...devices['Desktop Chrome'],
    baseURL: 'http://localhost:3000',
  },
})
