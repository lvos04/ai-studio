// Alleen de vaste recepten komen hier. De worker heeft de inhoud al
// vergeleken met het gekozen recept en de gecontroleerde web-ZIP.
import { readFileSync } from 'node:fs'
import { networkInterfaces } from 'node:os'
import { chromium } from 'playwright-core'

if (process.env.HOME !== '/werk' || Object.keys(networkInterfaces()).some((n) => n !== 'lo'))
  throw Error('Geen eigen browseromgeving')
const { recipe, html } = JSON.parse(readFileSync(0, 'utf8'))
const url = 'https://voorbeeld.test/'
const policy =
  "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; sandbox allow-scripts"
const browser = await chromium.launch({
  executablePath: '/browser/chrome-headless-shell',
  args: [
    '--disable-background-networking',
    '--disable-sync',
    '--no-proxy-server',
    '--disable-features=Translate',
    '--disable-gpu',
  ],
  timeout: 6500,
})
const result = { version: browser.version(), screens: [] }
try {
  for (const [width, height] of [
    [1280, 800],
    [390, 844],
  ]) {
    const screen = { width, height, checks: [], failed: '', denied: 0, errors: 0, png: '' }
    result.screens.push(screen)
    const context = await browser.newContext({
      acceptDownloads: false,
      viewport: { width, height },
      deviceScaleFactor: 1,
      locale: 'nl-NL',
      timezoneId: 'Europe/Amsterdam',
      serviceWorkers: 'block',
      reducedMotion: 'reduce',
      permissions: [],
    })
    try {
      const page = await context.newPage()
      page.setDefaultTimeout(1600)
      let first = true
      const error = () => {
        screen.errors++
      }
      page.on('pageerror', error)
      page.on('console', (m) => {
        if (m.type() === 'error') error()
      })
      page.on('popup', (p) => {
        error()
        void p.close()
      })
      page.on('download', (d) => {
        error()
        void d.cancel()
      })
      page.on('dialog', (d) => {
        error()
        void d.dismiss()
      })
      await context.route('**/*', (r) => {
        if (
          first &&
          r.request().url() === url &&
          r.request().method() === 'GET' &&
          r.request().isNavigationRequest()
        ) {
          first = false
          return r.fulfill({
            status: 200,
            body: html,
            contentType: 'text/html; charset=utf-8',
            headers: { 'Content-Security-Policy': policy },
          })
        }
        screen.denied++
        return r.abort()
      })
      const button = (name) => page.getByRole('button', { name, exact: true })
      const test = async (name, fn) => {
        screen.failed = name
        if (!(await fn())) throw Error('Afwijkende uitkomst')
        screen.checks.push(name)
        screen.failed = ''
      }
      try {
        await test('basis', async () => {
          await page.goto(url, { waitUntil: 'load', timeout: 3300 })
          await page.evaluate(() => document.fonts.ready)
          return !first && (await page.getByRole('heading', { level: 1 }).isVisible())
        })
        if (recipe === 'teller') {
          const value = () => page.locator('output').innerText()
          await test('nul', async () => (await value()) === '0')
          await test('verhogen', async () => {
            await button('Verhoog').click()
            return (await value()) === '1'
          })
          await test('verlagen', async () => {
            await button('Verlaag').click()
            return (await value()) === '0'
          })
          await test('herstellen', async () => {
            await button('Verlaag').click()
            await button('Herstel').click()
            return (await value()) === '0'
          })
        } else if (recipe === 'taken') {
          const input = page.getByRole('textbox', { name: 'Nieuwe taak' })
          const items = page.getByRole('listitem')
          await test('lege-invoer', async () => {
            await input.fill('  ')
            await button('Voeg toe').click()
            return (await items.count()) === 0
          })
          await test('toevoegen', async () => {
            await input.fill('Boodschappen')
            await button('Voeg toe').click()
            return (
              (await input.inputValue()) === '' &&
              (await items.count()) === 1 &&
              (await items.first().innerText()).includes('Boodschappen')
            )
          })
          await test('enter', async () => {
            await input.fill('Planten water geven')
            await input.press('Enter')
            return (
              (await items.count()) === 2 &&
              (await items.last().innerText()).includes('Planten water geven')
            )
          })
          await test('afronden', async () => {
            await button('Afronden').first().click()
            return (
              (await items.count()) === 1 &&
              (await items.first().innerText()).includes('Planten water geven')
            )
          })
        } else if (recipe === 'pagina') {
          const info = page.locator('#info')
          await test('ingeklapt', async () =>
            (await info.isHidden()) &&
            (await button('Meer informatie').getAttribute('aria-expanded')) === 'false')
          await test('openen', async () => {
            await button('Meer informatie').click()
            return (
              (await info.isVisible()) && (await button('Sluiten').getAttribute('aria-expanded')) === 'true'
            )
          })
          await test('sluiten', async () => {
            await button('Sluiten').press('Enter')
            return (await info.isHidden()) && (await button('Meer informatie').isVisible())
          })
        } else if (recipe === 'register') {
          const velden = page.locator('#velden input')
          const eerste = velden.first()
          const soorten = await velden.evaluateAll((items) => items.map((item) => item.dataset.soort))
          const lijst = page.locator('#regels>li')
          const zoeken = page.getByRole('searchbox')
          async function voegToe(naam) {
            for (const [i, soort] of soorten.entries()) {
              const veld = velden.nth(i)
              if (soort === 'keuze') await veld.check()
              else
                await veld.fill(
                  { tekst: i ? 'Vertrek' : naam, datum: '2027-01-21', aantal: '5', bedrag: '2.25' }[soort],
                )
            }
            await button('Regel toevoegen').click()
          }
          await test('verplicht', async () => {
            await button('Regel toevoegen').click()
            return (
              soorten.length >= 2 &&
              soorten.length <= 6 &&
              soorten[0] === 'tekst' &&
              (await lijst.count()) === 0
            )
          })
          await test('toevoegen', async () => {
            await voegToe('Linde')
            await voegToe('Berk')
            return (
              (await lijst.count()) === 2 &&
              (await lijst.first().innerText()).includes('Linde') &&
              (await lijst.last().innerText()).includes('Berk')
            )
          })
          await test('totalen', async () => {
            const sommen = await page.locator('#som b').allTextContents()
            const verwacht = soorten
              .filter((s) => ['keuze', 'aantal', 'bedrag'].includes(s))
              .map((s) => ({ keuze: '2 van 2', aantal: '10', bedrag: '€ 4,50' })[s])
            return JSON.stringify(sommen.map((v) => v.replaceAll(/\s/g, ' '))) === JSON.stringify(verwacht)
          })
          await test('zoeken', async () => {
            await zoeken.fill('LINDE')
            return (await lijst.count()) === 1 && (await lijst.first().innerText()).includes('Linde')
          })
          await test('annuleren', async () => {
            await button('Bewerk').click()
            await eerste.fill('Es')
            await button('Wijziging annuleren').click()
            return (await lijst.first().innerText()).includes('Linde')
          })
          await test('wijzigen', async () => {
            await button('Bewerk').click()
            await eerste.fill('Beuk')
            await button('Wijziging opslaan').click()
            return (await lijst.count()) === 2 && (await lijst.first().innerText()).includes('Beuk')
          })
          const invoer = page.locator('#gegevens')
          let kopie
          await test('kopie', async () => {
            await page.locator('summary').click()
            await button('Kopie maken').click()
            kopie = JSON.parse(await invoer.inputValue())
            return kopie.regels.length === 2 && kopie.regels[0][0] === 'Beuk'
          })
          await test('weigeren', async () => {
            await invoer.fill(JSON.stringify({ ...kopie, regels: [...kopie.regels, []] }))
            await button('Regels inlezen').click()
            return (
              (await lijst.count()) === 2 &&
              (await page.locator('#uitkomst').innerText()).includes('Geen regels toegevoegd')
            )
          })
          await test('verwijderen', async () => {
            await button('Verwijder').first().click()
            await button('Annuleren').click()
            if ((await lijst.count()) !== 2) return false
            await button('Verwijder').first().click()
            await button('Ja, verwijder').click()
            return (await lijst.count()) === 1 && (await lijst.first().innerText()).includes('Berk')
          })
          await test('terugzetten', async () => {
            await invoer.fill(JSON.stringify({ ...kopie, regels: [kopie.regels[0]] }))
            await button('Regels inlezen').click()
            await page.locator('summary').click()
            await page.evaluate(() => window.scrollTo(0, 0))
            return (
              (await lijst.count()) === 2 &&
              (await lijst.last().innerText()).includes('Beuk') &&
              (await invoer.inputValue()) === ''
            )
          })
        } else throw Error('Onbekend recept')
        await test('breedte', () =>
          page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
        await test('meldingen', async () => screen.errors === 0 && screen.denied === 0)
      } catch {
        if (!screen.failed) throw Error('Onbekende browserstap')
      }
      screen.png = (await page.screenshot({ type: 'png', animations: 'disabled', timeout: 2200 })).toString(
        'base64',
      )
    } finally {
      await context.close()
    }
  }
} finally {
  await browser.close()
}
process.stdout.write(JSON.stringify(result))
