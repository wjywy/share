import { defineConfig } from '@playwright/test'
import { existsSync } from 'node:fs'
const baseURL = 'http://127.0.0.1:18787'
export default defineConfig({
  testDir: './tests',
  workers: 1,
  reporter: 'list',
  timeout: 25000,
  use: {
    baseURL,
    channel:
      process.env.CHROME_CHANNEL ||
      (existsSync('/Applications/Google Chrome.app') ? 'chrome' : undefined),
    viewport: { width: 1280, height: 900 },
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    permissions: ['clipboard-read', 'clipboard-write'],
  },
  webServer: {
    command: 'cd ../server && go run .',
    env: {
      PORT: '18787',
      DB_FILE: ':memory:',
      OLLAMA_URL: 'http://127.0.0.1:1',
      DAILY_AT: 'off',
      DEEPSEEK_API_KEY: '',
      DEEPSEEK_API_KEY_FILE: '',
      PUBLIC_HOST: '',
      FEED_URL: 'http://127.0.0.1:18788/feed',
      FEED_TOKEN: '',
      X_BEARER_TOKEN: '',
      TIKTOK_ACCESS_TOKEN: '',
      DOUYIN_CLIENT_TOKEN: '',
      STATIC_DIR: '../web/dist',
    },
    url: baseURL + '/api/library',
    reuseExistingServer: false,
    timeout: 90000,
  },
})
