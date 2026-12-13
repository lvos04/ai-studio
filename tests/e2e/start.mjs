import { chromium, expect } from '@playwright/test'
import { readFileSync } from 'node:fs'

const [, , url, pad] = process.argv
if (!/^https:\/\/localhost:\d+$/.test(url)) throw Error('Alleen de lokale testpagina is toegestaan')
const browser = await chromium.launch({
  executablePath: process.env.LDS_CHROMIUM || undefined,
  args: ['--disable-background-networking', '--disable-sync', '--no-default-browser-check'],
})
try {
  const page = await browser.newPage({ ignoreHTTPSErrors: true, locale: 'nl-NL' })
  const fouten = []
  page.on('pageerror', () => fouten.push('paginafout'))
  await page.context().route('**/*', (r) => {
    if (new URL(r.request().url()).origin === url) return r.continue()
    fouten.push('extern verzoek')
    return r.abort()
  })
  await page.goto(url)
  await page.locator('[name=login]').fill('beheer')
  await page.locator('[name=password]').fill(readFileSync(pad, 'utf8').trim())
  await page.getByRole('button', { name: 'Aanmelden', exact: true }).click()
  await page.getByRole('navigation').getByText('Runners', { exact: true }).click()
  await expect(page.locator('.resource').filter({ hasText: 'Beschikbaar' })).toHaveCount(3, {
    timeout: 15000,
  })
  await page.getByRole('button', { name: 'Afmelden', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Welkom terug' })).toBeVisible()
  expect(fouten).toEqual([])
} finally {
  await browser.close()
}
