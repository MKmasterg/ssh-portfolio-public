const { defineConfig, devices } = require('@playwright/test');

module.exports = defineConfig({
  testDir: './integration',
  testMatch: '**/*.spec.js',
  timeout: 90000,
  expect: { timeout: 20000 },
  fullyParallel: false,
  workers: 1,
  reporter: [['list']],
  outputDir: process.env.PORTFOLIO_TEST_OUTPUT || 'test-results/playwright',
  use: { baseURL: process.env.PORTFOLIO_TEST_URL, trace: 'retain-on-failure', screenshot: 'only-on-failure' },
  projects: [
    { name: 'desktop-chromium-900x700', use: { browserName: 'chromium', viewport: { width: 900, height: 700 } } },
    { name: 'touch-chromium-390x700', use: { ...devices['Pixel 7'], viewport: { width: 390, height: 700 } } },
    {
      name: 'touch-webkit-390x700',
      use: {
        ...devices['iPhone 13'],
        viewport: { width: 390, height: 700 },
        // The WebKit Linux network process can inherit a desktop proxy. The
        // integration stack uses a direct loopback connection.
        launchOptions: { env: { ...process.env, GIO_USE_PROXY_RESOLVER: 'dummy' } },
      },
    },
  ],
});
