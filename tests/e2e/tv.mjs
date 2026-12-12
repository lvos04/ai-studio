import { chromium, expect } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
const [origin, source] = process.argv.slice(2)
if (!origin.startsWith('https://localhost:')) throw Error('Lokaal testadres vereist')
const browser = await chromium.launch({ executablePath: process.env.LDS_CHROMIUM || undefined })
try {
  const page = await browser.newPage({ ignoreHTTPSErrors: true, viewport: { width: 1366, height: 900 } })
  await page.route('**/*', (r) => (new URL(r.request().url()).origin === origin ? r.continue() : r.abort()))
  await page.goto(origin)
  await page.locator('#code').fill(readFileSync(source, 'utf8'))
  await page.getByRole('button', { name: 'Verbinden' }).click()
  const screen = page.locator('#beeld')
  await expect(screen).toHaveAttribute('data-revision', '1', { timeout: 12000 })
  const first = await screen.screenshot()
  await page.getByRole('button', { name: /Rechts/ }).click()
  await expect(screen).toHaveAttribute('data-revision', '2', { timeout: 12000 })
  const second = await screen.screenshot()
  expect(first.equals(second)).toBeFalsy()
  await page.keyboard.press('Enter')
  await expect(screen).toHaveAttribute('data-revision', '3', { timeout: 12000 })
  await page.screenshot({ path: join(process.env.KETEN, 'os', '05-browser.png') })
  const status = await page.evaluate(
    async () =>
      (
        await fetch('/invoer', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ key: 'niet-toegestaan', code: '' }),
        })
      ).status,
  )
  expect(status).toBe(403)
  console.log('Browserbediening en weigering van een onbekende toets bevestigd')
} finally {
  await browser.close()
}
