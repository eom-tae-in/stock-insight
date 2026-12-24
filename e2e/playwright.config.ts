import { defineConfig, devices } from '@playwright/test'

// 먼저 infra/local/compose.yaml로 전체를 띄운다.
export default defineConfig({
  testDir: 'tests',
  forbidOnly: true,
  retries: 0,
  workers: 1, // RabbitMQ와 서비스를 껐다 켜는 검사가 있어 함께 돌리지 않는다
  reporter: 'list',
  use: {
    ...devices['Desktop Chrome'],
    baseURL: 'http://localhost:3000',
  },
})
