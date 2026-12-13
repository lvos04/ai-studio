import { test, observe } from './contract'
import { extraPagina, sluit } from './dekking'
import { expect, type Locator, type BrowserContext } from '@playwright/test'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { join } from 'node:path'

const origin = process.env.LDS_ORIGIN!
const lab = process.env.LDS_TEST_ROOT!
const keten = process.env.KETEN!
const uitvoer = join(keten, 'logs', 'rondleiding')
const som = (x: Buffer) => createHash('sha256').update(x).digest('hex')

function tijd(ms: number) {
  return new Date(Math.max(0, Math.round(ms))).toISOString().slice(11, 23)
}

test('Van opdracht tot onderbouwde download in één ononderbroken schermopname', async ({
  browser,
  page: aanmelden,
}) => {
  test.setTimeout(195000)
  if (
    process.env.LDS_LAB !== '1' ||
    !/^https:\/\/localhost:\d+$/.test(origin) ||
    !lab.startsWith(join(keten, 'tmp') + '/')
  )
    throw Error('Alleen in het tijdelijke testlab opnemen')
  mkdirSync(uitvoer, { recursive: true })
  const fouten: string[] = []
  const lokaal = async (ctx: BrowserContext) => {
    await ctx.route('**/*', (r) => {
      if (new URL(r.request().url()).origin !== origin) {
        fouten.push('Verzoek buiten de tijdelijke omgeving')
        return r.abort()
      }
      return r.continue()
    })
  }
  await lokaal(aanmelden.context())
  await aanmelden.goto('/')
  await aanmelden.locator('[name=login]').fill('beheer')
  await aanmelden.locator('[name=password]').fill(readFileSync(join(lab, 'aanmelding'), 'utf8').trim())
  await aanmelden.getByRole('button', { name: 'Aanmelden', exact: true }).click()
  await expect(aanmelden.getByRole('heading', { name: 'Overzicht', exact: true })).toBeVisible()

  // De aanmelding en het overnemen van de tijdelijke identiteit blijven buiten de opname.
  const formaat = { width: 1440, height: 960 }
  const opname = await browser.newContext({
    baseURL: origin,
    ignoreHTTPSErrors: true,
    locale: 'nl-NL',
    timezoneId: 'Europe/Amsterdam',
    viewport: formaat,
    deviceScaleFactor: 1,
    storageState: await aanmelden.context().storageState(),
    recordVideo: { dir: join(lab, 'opname'), size: formaat },
  })
  await lokaal(opname)
  observe(opname)
  const p = await extraPagina(opname)
  const begin = performance.now()
  const tijdlijn: { ms: number; tekst: string }[] = []
  const uitleg = (tekst: string) => tijdlijn.push({ ms: performance.now() - begin, tekst })
  const film = p.video()!
  const knop = (name: string) => p.getByRole('button', { name, exact: true }).first()
  const kop = (name: string) => expect(p.getByRole('heading', { name, exact: true }).first()).toBeVisible()
  const venster = p.getByRole('dialog')
  // Alleen voor de leesduur van de demonstratie. De controles wachten zelf op hun eigen toestand.
  const lezen = (ms = 1350) => p.waitForTimeout(ms)
  const kies = async (v: Locator) => {
    await v.scrollIntoViewIfNeeded()
    await v.hover()
    await lezen(370)
    await v.click()
  }
  const typ = async (v: Locator, tekst: string) => {
    await v.fill('')
    await v.pressSequentially(tekst, { delay: 43 })
  }
  const download = async (name: string) => {
    const klaar = p.waitForEvent('download')
    await kies(p.getByRole('link', { name, exact: true }).first())
    const file = await klaar
    expect(await file.failure()).toBeNull()
    return readFileSync((await file.path())!)
  }
  p.on('pageerror', () => fouten.push('Fout in de webinterface'))
  p.on('response', (r) => {
    if (r.status() >= 400) fouten.push('HTTP ' + r.status())
  })
  let id = '',
    pakket = '',
    bewijs = ''
  try {
    await p.goto('/')
    await kop('Overzicht')
    await p.evaluate(() => document.fonts.ready)
    uitleg('Studio draait in een lokaal lab. Drie gekoppelde workers staan klaar.')
    await lezen(2550)
    await kies(p.getByRole('navigation').getByRole('link', { name: 'Projecten', exact: true }))
    await kop('Projecten')
    uitleg('We maken een eigen webproject voor een buurtmarkt.')
    await kies(knop('Nieuw project'))
    await typ(venster.getByLabel('Projectnaam'), 'Buurtmarkt')
    await venster.getByRole('checkbox').check()
    await lezen(1650)
    await kies(knop('Project maken'))
    await kop('Buurtmarkt')
    await expect(p.getByText('Gesynchroniseerd', { exact: true }).first()).toBeVisible()
    uitleg('De bron staat in de lokale Git-dienst. Voor de bouw reserveren we een runner.')
    await lezen()
    await kies(knop('Runner maken'))
    await typ(venster.locator('[name=name]'), 'Markt Web')
    await venster.getByRole('checkbox').check()
    await lezen(1850)
    await kies(knop('Runner aanmaken'))
    await expect(venster).toHaveCount(0)
    await kies(p.getByRole('navigation').getByRole('link', { name: 'Runners', exact: true }))
    await expect(p.locator('.resource').filter({ hasText: 'Markt Web' }).first()).toContainText(
      'Beschikbaar',
    )
    await lezen(1950)
    await kies(p.getByRole('navigation').getByRole('link', { name: 'Projecten', exact: true }))
    await kies(p.locator('.projectLink').filter({ hasText: 'Buurtmarkt' }))
    await kop('Buurtmarkt')
    uitleg('Het recept is een takenlijst. Met /doel beschrijven we waarvoor die dient.')
    await typ(
      p.getByLabel('Opdracht', { exact: true }),
      '/doel Houd de voorbereidingen voor de buurtmarkt bij.',
    )
    await expect(p.getByLabel('Bouwrecept')).toHaveValue('taken')
    await lezen(900)
    uitleg('We kiezen zelf één toetsbare eis uit een lokaal document.')
    await p.locator('.compose input[type=file]').setInputFiles({
      name: 'buurtmarkt.md',
      mimeType: 'text/markdown',
      buffer: Buffer.from('Een taak toevoegen en afronden.'),
    })
    await p.getByLabel('Brondocument').selectText()
    await lezen(1350)
    await kies(knop('Eis toevoegen'))
    await kies(p.locator('.compose details > summary'))
    uitleg('Voor vrijgave moet een andere worker de app op twee schermbreedtes bedienen.')
    await p.getByLabel('Automatische browserproef vereisen').check()
    await lezen(2050)
    await kies(knop('Bekijk voorstel'))
    await expect(venster).toContainText('Browserproef op twee breedtes')
    uitleg('Het voorstel legt de stappen, de kostenlimiet en de controles vooraf vast.')
    await lezen(2400)
    await venster.getByText('Buiten deze opdracht', { exact: true }).scrollIntoViewIfNeeded()
    await lezen(1850)
    await kies(knop('Start volgens plan'))
    await expect(venster).toHaveCount(0)
    await kies(knop('Taakbord'))
    await expect(p.locator('.taskCard')).toHaveCount(5)
    uitleg('Op het taakbord volgen we de bouw en de onafhankelijke controle.')
    await lezen(3800)
    await kies(knop('Werkruimte'))
    const scherm = p.getByRole('region', { name: 'Browserbewijs' })
    await expect(scherm).toContainText('390 × 844 · 7 controles', { timeout: 55000 })
    uitleg('De controleworker bewaart de metingen en twee schermafbeeldingen.')
    await scherm.evaluate((e) => e.scrollIntoView({ block: 'center' }))
    await lezen(1700)
    await kies(knop('Telefoon bekijken'))
    await expect(venster.locator('img')).toBeVisible()
    await lezen(2250)
    await p.keyboard.press('Escape')
    await kies(knop('Bekijk preview'))
    const frame = p.frameLocator('iframe')
    uitleg('In het getoetste pakket voegen we een taak toe en ronden die weer af.')
    await typ(frame.getByLabel('Nieuwe taak'), 'Marktkramen klaarzetten')
    await kies(frame.getByRole('button', { name: 'Voeg toe' }))
    await expect(frame.locator('li')).toHaveCount(1)
    await lezen(1600)
    await kies(frame.getByRole('button', { name: 'Afronden' }))
    await expect(frame.locator('li')).toHaveCount(0)
    await lezen(1150)
    uitleg('Een mens beoordeelt de exacte versie. Zonder akkoord volgt geen uitgave.')
    await kies(knop('Beoordelen'))
    await expect(venster).toContainText('14 controles op twee breedtes')
    await typ(venster.locator('[name=reason]'), 'De taak verscheen en verdween na afronden.')
    for (const c of await venster.getByRole('checkbox').all()) await c.check()
    await lezen(1750)
    await kies(knop('Proefversie vrijgeven'))
    await kop('Uitgaven')
    await expect(p.getByText('Tag en alle drie bestanden teruggelezen')).toBeVisible()
    uitleg('Studio heeft de uitgave teruggelezen uit de lokale Git-dienst.')
    await lezen(1900)
    const zip = await download('Webpakket')
    const manifest = await download('Uitgiftebewijs')
    const doc = JSON.parse(manifest.toString())
    expect(doc.digest).toBe(som(zip))
    expect(doc.browser.digest).toBe(doc.digest)
    expect(doc.browser.commit).toBe(doc.commit)
    expect(doc.browser.screens).toHaveLength(2)
    expect(doc.proposal.previewed).toBe(true)
    expect(doc.requirements).toEqual(['Een taak toevoegen en afronden.'])
    id = doc.commit
    pakket = doc.digest
    bewijs = som(manifest)
    uitleg('De vingerafdruk van de download komt overeen met het uitgiftebewijs.')
    await lezen(3100)
    expect(fouten).toEqual([])
    expect(opname.pages()).toHaveLength(1)
    writeFileSync(join(uitvoer, 'webpakket.zip'), zip)
    writeFileSync(join(uitvoer, 'uitgiftebewijs.json'), manifest)
  } finally {
    await sluit(opname)
  }
  const pad = join(uitvoer, 'Studio.webm')
  await film.saveAs(pad)
  const info = JSON.parse(
    execFileSync('ffprobe', [
      '-v',
      'error',
      '-select_streams',
      'v',
      '-of',
      'json',
      '-show_entries',
      'stream=width,height:format=duration',
      pad,
    ]).toString(),
  )
  expect(info.streams).toEqual([formaat])
  const lengte = Number(info.format.duration) * 1000
  expect(lengte).toBeGreaterThan(tijdlijn.at(-1)!.ms + 1000)
  expect(lengte).toBeLessThan(150000)
  const tekst = tijdlijn.map((v, i) => {
    const eind = Math.min(tijdlijn[i + 1]?.ms ?? lengte, v.ms + 7700) - 80
    expect(eind - v.ms).toBeGreaterThan(1700)
    return i + 1 + '\n' + tijd(v.ms) + ' --> ' + tijd(eind) + '\n' + v.tekst + '\n'
  })
  writeFileSync(join(uitvoer, 'Studio.vtt'), 'WEBVTT\n\n' + tekst.join('\n'))
  writeFileSync(
    join(uitvoer, 'meting.json'),
    JSON.stringify(
      {
        commit: id,
        pakket_sha256: pakket,
        bewijs_sha256: bewijs,
        video_sha256: som(readFileSync(pad)),
        lengte_ms: lengte,
        formaat,
        tijdlijn,
      },
      null,
      2,
    ),
  )
  console.log(
    'F169 PASS De takenlijst in één opgenomen gebruikerssessie maken, bedienen en vrijgeven en de download vergelijken met het bewijs',
  )
})
