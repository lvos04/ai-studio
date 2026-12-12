import { defineConfig } from '@playwright/test'
import { join } from 'node:path'
const keten = process.env.KETEN!
export default defineConfig({
  testDir: '.',
  testMatch: process.env.LDS_SCENARIO === 'functies' ? 'functies.spec.ts' : 'studio.spec.ts',
  snapshotPathTemplate: '{testDir}/referentie/{arg}{ext}',
  updateSnapshots: 'none',
  workers: 1,
  fullyParallel: false,
  timeout: 140000,
  expect: { timeout: 18000 },
  retries: 0,
  outputDir: join(keten, 'tmp', 'browserproef'),
  reporter: [
    ['line'],
    [
      'junit',
      {
        outputFile: join(
          keten,
          'logs',
          process.env.LDS_TEST_INCIDENT === '1'
            ? 'incident.xml'
            : process.env.LDS_TEST_APP === '1'
              ? 'webimage.xml'
              : process.env.LDS_TEST_CLI === '1'
                ? 'cli-browser.xml'
                : process.env.LDS_TEST_IMPORT === '1'
                  ? 'import.xml'
                  : process.env.LDS_TEST_SIGN === '1'
                    ? 'ondertekening.xml'
                    : process.env.LDS_SCENARIO === 'functies'
                      ? 'functies.xml'
                      : 'browser.xml',
        ),
      },
    ],
  ],
  use: {
    actionTimeout: 9500,
    baseURL: process.env.LDS_ORIGIN,
    ignoreHTTPSErrors: true,
    locale: 'nl-NL',
    timezoneId: 'Europe/Amsterdam',
    viewport: { width: 1440, height: 960 },
    deviceScaleFactor: 1,
    acceptDownloads: true,
    launchOptions: {
      executablePath: process.env.LDS_CHROMIUM || undefined,
      args: [
        '--disable-background-networking',
        '--disable-sync',
        '--no-default-browser-check',
        '--disable-extensions',
        '--disable-dev-shm-usage',
      ],
    },
    trace: 'off',
    screenshot: 'off',
    video: 'off',
  },
})
