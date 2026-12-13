// Bedien de werkelijk verpakte rapportage vanaf schijf, zonder webserver.
import { chromium, expect } from '@playwright/test'
import { pathToFileURL } from 'node:url'
import { resolve, join } from 'node:path'
import { readFileSync } from 'node:fs'

const root = resolve(process.argv[2])
const manifest = JSON.parse(readFileSync(join(root, 'bewijs/manifest.json'), 'utf8'))
const n = manifest.telling
const url = pathToFileURL(join(root, 'RAPPORT.html')).href
const browser = await chromium.launch({
  executablePath: process.env.LDS_CHROMIUM || undefined,
  args: [
    '--disable-background-networking',
    '--disable-sync',
    '--disable-extensions',
    '--disable-dev-shm-usage',
  ],
})
try {
  const p = await browser.newPage({ locale: 'nl-NL', viewport: { width: 1360, height: 940 } })
  const fouten = []
  p.on('pageerror', () => fouten.push('Fout in rapportcode'))
  p.on('console', (msg) => {
    if (msg.type() === 'error') fouten.push('Melding in browser')
  })
  await p.route('**/*', (r) => {
    if (r.request().url() === url || r.request().url().startsWith('data:')) return r.continue()
    fouten.push('Onverwacht verzoek')
    return r.abort()
  })
  await p.goto(url)
  const nav = (name) => p.locator('nav').getByRole('button', { name, exact: true }).click()
  const tel = (num, max) => expect(p.locator('#aantal')).toHaveText(num + ' van ' + max)
  const zoek = p.getByRole('searchbox')
  const breedte = async () =>
    expect(await p.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(
      p.viewportSize().width,
    )
  await tel(n.criteria, n.criteria)
  await breedte()
  await p
    .getByRole('button', { name: /Gedeeltelijk getoetst/ })
    .first()
    .click()
  await tel(n.DEELS, n.criteria)
  await p.getByRole('combobox').selectOption('BLOCKED')
  await tel(n.BLOCKED, n.criteria)
  await zoek.fill('B-07')
  await tel(1, n.criteria)
  await zoek.fill('onbekende losse zoekopdracht')
  await tel(0, n.criteria)
  await p.getByRole('button', { name: 'Wis de filters' }).click()
  await tel(n.criteria, n.criteria)
  await nav('Functies')
  await tel(n.functies, n.functies)
  await zoek.fill('F115')
  await tel(1, n.functies)
  await nav('API')
  await tel(n.api, n.api)
  await zoek.fill('/v1/runners/{id}/upgrade')
  await tel(1, n.api)
  await nav('Commando’s')
  await tel(n.stappen, n.stappen)
  await p.locator('#stappen summary').first().click()
  await expect(p.locator('#stappen pre').first()).toHaveText(manifest.stappen[0].commando)
  await p.locator('.risico summary').click()
  const uitslagen = p.locator('.risico tbody tr')
  await expect(uitslagen).toHaveCount(4)
  for (const [i, x] of manifest.meldingen.invoer.entries()) {
    await expect(uitslagen.nth(i).locator('td').first()).toHaveText(x.onderdeel)
    await expect(uitslagen.nth(i).locator('td').nth(2)).toHaveText(String(x.aantal))
  }
  await p.locator('.drukproef summary').click()
  await expect(p.locator('.drukproef tbody tr')).toHaveCount(4)
  await expect(p.locator('.drukproef tbody tr').last().locator('td').first()).toHaveText('8')
  await nav('Schermbeelden')
  await tel(n.beelden, n.beelden)
  if (manifest.vmproef) {
    await zoek.fill('TrueNAS VM installatietest')
    await tel(manifest.vmproef.beelden, n.beelden)
    const eerste = p.locator('.beeld:visible').first()
    await eerste.click()
    await expect(p.getByRole('dialog')).toBeVisible()
    await expect(p.locator('#nummer')).toHaveText('1 / ' + manifest.vmproef.beelden)
    await p.keyboard.press('Escape')
    await zoek.fill('')
    await tel(n.beelden, n.beelden)
  }
  const thumbs = p.locator('.beeld')
  await expect(thumbs).toHaveCount(n.beelden)
  const foutenBeeld = await p.locator('.beeld img').evaluateAll(async (beelden) => {
    const lijst = []
    for (const foto of beelden) {
      foto.loading = 'eager'
      try {
        await foto.decode()
        if (foto.naturalWidth <= 0 || foto.naturalHeight <= 0) lijst.push('leeg')
      } catch {
        lijst.push('onleesbaar')
      }
    }
    return lijst
  })
  expect(foutenBeeld).toEqual([])
  const spelers = p.locator('.film')
  await expect(spelers).toHaveCount(manifest.vmproef ? 3 : 2)
  for (const [index, speler] of (await spelers.all()).entries()) {
    const knop = speler.locator('summary')
    await knop.click()
    const video = speler.locator('video')
    await video.evaluate(async (v) => {
      v.muted = true
      await v.play()
    })
    await expect.poll(() => video.evaluate((v) => v.currentTime)).toBeGreaterThan(0)
    if (index === 0) {
      const opname = JSON.parse(readFileSync(join(root, 'bewijs/stukken/rondleiding/meting.json'), 'utf8'))
      await expect
        .poll(() => video.evaluate((v) => v.textTracks[0].cues?.length))
        .toBe(opname.tijdlijn.length)
      await expect.poll(() => video.evaluate((v) => v.textTracks[0].activeCues?.length)).toBe(1)
      expect(await video.evaluate((v) => [v.videoWidth, v.videoHeight])).toEqual([1440, 960])
      await video.evaluate((v) => {
        v.textTracks[0].mode = 'disabled'
      })
      await expect.poll(() => video.evaluate((v) => v.textTracks[0].mode)).toBe('disabled')
    }
    if (index === 2) {
      await expect
        .poll(() => video.evaluate((v) => v.textTracks[0].cues?.length))
        .toBe(manifest.vmproef.film.tekst)
      await expect.poll(() => video.evaluate((v) => v.textTracks[0].activeCues?.length)).toBe(1)
      expect(await video.evaluate((v) => [v.videoWidth, v.videoHeight])).toEqual([1480, 1000])
    }
    await video.evaluate((v) => v.pause())
    await knop.click()
  }
  await thumbs.first().click()
  const kijker = p.getByRole('dialog')
  await expect(kijker).toBeVisible()
  await p.keyboard.press('ArrowRight')
  await expect(p.locator('#nummer')).toHaveText('2 / ' + n.beelden)
  await p.getByRole('button', { name: 'Ware grootte' }).click()
  await p.getByRole('button', { name: 'Passend' }).click()
  await p.keyboard.press('ArrowLeft')
  await expect(p.locator('#nummer')).toHaveText('1 / ' + n.beelden)
  await p.keyboard.press('Escape')
  await expect(kijker).toHaveCount(0)
  for (const width of [390, 320]) {
    await p.setViewportSize({ width, height: 844 })
    for (const name of ['Acceptatie', 'Functies', 'API', 'Commando’s', 'Schermbeelden']) {
      await nav(name)
      await breedte()
    }
    await thumbs.first().click()
    await p.getByRole('button', { name: 'Volgende →' }).click()
    await p.getByRole('button', { name: '← Vorige' }).click()
    await p.getByRole('button', { name: 'Sluiten' }).click()
  }
  expect(fouten).toEqual([])
  await p.setViewportSize({ width: 1360, height: 940 })
  await nav('Acceptatie')
  await p.evaluate(() => scrollTo(0, 0))
  if (process.argv[3]) await p.screenshot({ path: process.argv[3] })
  console.log(
    'Rapport vanaf schijf bediend op drie breedtes · vijf onderdelen, alle beelden, videoweergave, filters en toetsenbord gecontroleerd',
  )
} finally {
  await browser.close()
}
