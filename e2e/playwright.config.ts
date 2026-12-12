import { defineConfig } from '@playwright/test'

// 端到端测试：后端（开发模式 + 演示数据）、买家网页、后台网页都在本机起起来，跑一遍主流程。
// 本地如果三个服务已经开着，会直接复用（CI 里每次都重新启动）。
export default defineConfig({
  testDir: './tests',
  timeout: 120_000,
  expect: { timeout: 15_000 },
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
  use: {
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    locale: 'zh-CN',
  },
  webServer: [
    {
      command: './scripts/backend.sh',
      url: 'http://127.0.0.1:8080/api/v1/market/games',
      timeout: 180_000,
      reuseExistingServer: !process.env.CI,
      stdout: 'pipe',
    },
    {
      command: 'npx vite --host 127.0.0.1 --port 5173 --strictPort',
      cwd: '../buyer-app',
      env: { API_TARGET: 'http://127.0.0.1:8080' },
      url: 'http://127.0.0.1:5173',
      timeout: 180_000,
      reuseExistingServer: !process.env.CI,
    },
    {
      command: 'npx vite --host 127.0.0.1 --port 5174 --strictPort',
      cwd: '../console',
      env: { API_TARGET: 'http://127.0.0.1:8080' },
      url: 'http://127.0.0.1:5174',
      timeout: 120_000,
      reuseExistingServer: !process.env.CI,
    },
  ],
})
