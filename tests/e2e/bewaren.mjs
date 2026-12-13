import { chromium, expect as browserExpect } from '@playwright/test'
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs'
import { bewaarBereik } from './bereik.mjs'
import { bewaking } from './bewaking.mjs'
import { createHash } from 'node:crypto'
import { join } from 'node:path'

// Een gekoppelde worker meldt zich elke acht seconden, ook bij een nieuwe runner.
const expect = browserExpect.configure({ timeout: 18000 })
const [, , url, pad, fase, vergelijk, optie] = process.argv
const metProef = optie === '--browser'
const groep = metProef ? 'zipbrowser' : 'bewaren'
if (
  !/^https:\/\/localhost:\d+$/.test(url) ||
  !['nieuw', 'terug', 'ingetrokken', 'vervanging', 'opvolgers'].includes(fase)
)
  throw Error('Alleen de eigen Studio met vaste lokale poorten is toegestaan')
const map = join(process.env.KETEN, 'logs', groep)
mkdirSync(map, { recursive: true })
const bestand = join(map, 'meting.json')
const som = (inhoud) => createHash('sha256').update(inhoud).digest('hex')
const browser = await chromium.launch({
  executablePath: process.env.LDS_CHROMIUM || undefined,
  args: ['--disable-background-networking', '--disable-sync', '--no-default-browser-check'],
})
const naam = 'Leesclub'
const controle = process.env.LDS_TEST_SCHEMA === '1' ? bewaking(url, groep, fase) : null
try {
  const p = await browser.newPage({
    ignoreHTTPSErrors: true,
    locale: 'nl-NL',
    viewport: { width: 1440, height: 960 },
  })
  p.setDefaultTimeout(18000)
  controle?.observe(p.context())
  if (process.env.LDS_CI_DIR)
    await p.coverage.startJSCoverage({ resetOnNavigation: false, reportAnonymousScripts: false })
  const knop = (naam, r = p) => r.getByRole('button', { name: naam, exact: true })
  const kop = (naam) => expect(p.getByRole('heading', { name: naam, exact: true }).first()).toBeVisible()
  const nav = (naam) => p.getByRole('navigation').getByText(naam, { exact: true }).click()
  const box = p.getByRole('dialog')
  const kaart = (naam) =>
    p
      .locator('.resource')
      .filter({ has: p.locator('.pair > b').filter({ hasText: new RegExp('^' + naam + '$') }) })
  const foto = async (naam) =>
    p.screenshot({ path: join(map, naam + '.png'), animations: 'disabled', fullPage: true })
  const fouten = []
  p.on('pageerror', () => fouten.push('Fout in de pagina'))
  await p.context().route('**/*', (r) => {
    if (new URL(r.request().url()).origin === url) return r.continue()
    fouten.push('Verzoek buiten de werkplaats')
    return r.abort()
  })
  const download = async (label) => {
    const gestart = p.waitForEvent('download')
    await p.getByRole('link', { name: label, exact: true }).first().click()
    const f = await gestart
    expect(await f.failure()).toBeNull()
    return readFileSync(await f.path())
  }
  await p.goto(url)
  await p.locator('[name=login]').fill('beheer')
  await p.locator('[name=password]').fill(readFileSync(pad, 'utf8').trim())
  await knop('Aanmelden').click()
  await kop('Overzicht')
  await nav('Runners')
  const serie = ['Bouw', 'Ontwerp', 'Controle']
  const vervangen = 'Lokale worker vervangen'
  for (const rol of serie) {
    const kaartje = kaart(rol + ' 01')
    await expect(kaartje).toHaveCount(1)
    const weg = fase === 'opvolgers' || (['ingetrokken', 'vervanging'].includes(fase) && rol === 'Controle')
    await expect(kaartje).toContainText(weg ? 'Ingetrokken' : 'Beschikbaar', { timeout: 20000 })
    await expect(knop('Koppeling intrekken', kaartje)).toHaveCount(weg ? 0 : 1)
    await expect(knop(vervangen, kaartje)).toHaveCount(weg && fase !== 'opvolgers' ? 1 : 0)
    if (!weg) await expect(kaartje).toContainText('Lokale werkplaats')
  }
  if (metProef) {
    await expect(kaart('Controle 01')).toContainText('Browserproef met Playwright')
    await expect(kaart('Ontwerp 01')).not.toContainText('Browserproef met Playwright')
    await expect(kaart('Bouw 01')).not.toContainText('Browserproef met Playwright')
    if (fase === 'nieuw') await foto('214-controleworker')
  }
  if (fase === 'ingetrokken') {
    await foto('178-ingetrokken')
  }
  if (fase === 'vervanging') {
    let opdrachten = 0
    p.on('request', (r) => {
      if (r.url().endsWith('/replace-local')) opdrachten++
    })
    p.once('dialog', (d) => d.accept('Controle anders'))
    await knop(vervangen, kaart('Controle 01')).click()
    await expect(knop(vervangen, kaart('Controle 01'))).toBeVisible()
    expect(opdrachten).toBe(0)
    for (const rol of ['Controle', 'Ontwerp', 'Bouw']) {
      const oud = rol + ' 01'
      const kaartje = kaart(oud)
      if (rol !== 'Controle') {
        p.once('dialog', (d) => d.accept(oud))
        await knop('Koppeling intrekken', kaartje).click()
        await expect(kaartje).toContainText('Ingetrokken')
      }
      const antwoord = p.waitForResponse((r) => r.url().endsWith('/replace-local'))
      p.once('dialog', (d) => d.accept(oud))
      await knop(vervangen, kaartje).click()
      const reactie = await antwoord
      expect(reactie.status(), 'Vervang uitsluitend een ingetrokken eigen koppeling').toBe(200)
      const gegevens = await reactie.json()
      expect(Object.keys(gegevens)).toEqual(['id'])
      expect(gegevens.id).toMatch(/^[a-f0-9]{24}$/)
      await expect(knop(vervangen, kaartje)).toHaveCount(0)
      await expect(kaart(rol + ' 02')).toContainText('Beschikbaar')
      await expect(kaartje).toContainText('Ingetrokken')
      if (rol === 'Controle') {
        const kop = reactie.request().headers()
        const uitkomst = await p.evaluate(
          async ({ adres, csrf, key, naam }) => {
            const stuur = async (id, confirm) => {
              const r = await fetch(adres, {
                method: 'POST',
                headers: { 'X-LDS-CSRF': csrf, 'Idempotency-Key': id, 'Content-Type': 'application/json' },
                body: JSON.stringify({ confirm }),
              })
              return { status: r.status, id: (await r.json()).id }
            }
            return [
              await stuur(key, naam),
              await stuur(key, naam + '!'),
              await stuur(crypto.randomUUID(), naam),
            ]
          },
          { adres: reactie.url(), csrf: kop['x-lds-csrf'], key: kop['idempotency-key'], naam: oud },
        )
        expect(uitkomst[0]).toEqual({ status: 200, id: gegevens.id })
        expect(uitkomst[1].status).toBe(409)
        expect(uitkomst[2].status).toBe(403)
      }
    }
    await expect(kaart('Bibliotheek')).toContainText('Ingetrokken')
    await expect(p.locator('.toast')).toHaveCount(0)
    await foto('200-nieuwe-werkers')
  }
  if (fase === 'opvolgers') {
    for (const rol of serie) {
      await expect(kaart(rol + ' 02')).toContainText('Beschikbaar')
      await expect(kaart(rol + ' 02')).toContainText('Lokale werkplaats')
      await expect(kaart(rol + ' 03')).toHaveCount(0)
    }
    await expect(kaart('Bibliotheek')).toContainText('Ingetrokken')
    await knop('Nieuwe runner').first().click()
    await box.locator('[name=name]').fill('Nieuwe bibliotheek')
    await expect(box.locator('[name=node] option:checked')).toContainText('Bouw 02')
    await box.getByRole('checkbox').check()
    await knop('Runner aanmaken', box).click()
    await expect(box).toHaveCount(0)
    await nav('Runners')
    await expect(kaart('Nieuwe bibliotheek')).toContainText('Beschikbaar')
  }
  await nav('Projecten')
  if (fase === 'nieuw') {
    await knop('Nieuw project', p.locator('header')).click()
    await box.getByLabel('Projectnaam').fill(naam)
    await box.getByRole('checkbox').check()
    await knop('Project maken', box).click()
    await kop(naam)
    await expect(p.getByText('Gesynchroniseerd', { exact: true }).first()).toBeVisible()
    await knop('Runner maken').first().click()
    await box.locator('[name=name]').fill('Bibliotheek')
    await box.getByRole('checkbox').check()
    await knop('Runner aanmaken', box).click()
    await expect(box).toHaveCount(0)
    await nav('Runners')
    await expect(kaart('Bibliotheek')).toContainText('Beschikbaar')
    await nav('Projecten')
  }
  await p.locator('.projectLink').filter({ hasText: naam }).click()
  await kop(naam)
  const proef = async (opdracht) => {
    const invoer = p.getByLabel('Opdracht', { exact: true })
    if (fase === 'nieuw') await expect(p.locator('.prompt > span')).toHaveText('/doel')
    await invoer.fill(opdracht)
    await expect(p.locator('.prompt > span')).toHaveCount(0)
    await expect(invoer).toHaveValue(opdracht)
    await p.getByLabel('Bouwrecept').selectOption('pagina')
    if (metProef) {
      await p.locator('.compose details > summary').click()
      const vereiste = p.getByLabel('Automatische browserproef vereisen')
      await expect(vereiste).toBeEnabled()
      await vereiste.check()
    }
    await knop('Start opdracht').click()
    if (metProef) {
      const proef = p.getByRole('region', { name: 'Browserbewijs' }).first()
      await expect(proef).toBeVisible({ timeout: 58000 })
      await expect(proef).toContainText('1280 × 800 · 6 controles')
      await expect(proef).toContainText('390 × 844 · 6 controles')
      await expect(proef.locator('.screenResult')).toHaveCount(2)
      await foto(fase === 'nieuw' ? '214-eerste-proef' : '216-tweede-proef')
    }
    await knop('Bekijk preview').click({ timeout: 45000 })
    const frame = p.frameLocator('iframe')
    await expect(frame.locator('main')).toContainText(opdracht.slice(6))
    await frame.getByRole('button', { name: 'Meer informatie' }).click()
    await expect(frame.locator('#info')).toBeVisible()
    await frame.getByRole('button', { name: 'Sluiten' }).click()
    await expect(frame.locator('#info')).toBeHidden()
  }
  if (fase === 'nieuw') {
    await proef('/doel Maak een uitnodiging voor de eerste leesavond')
    await nav('Goedkeuringen')
    await knop('Beoordelen').click()
    if (metProef) await expect(box).toContainText('12 controles op twee breedtes')
    await box.locator('[name=reason]').fill('De tekst over de leesavond opent en sluit.')
    for (const c of await box.getByRole('checkbox').all()) await c.check()
    await knop('Proefversie vrijgeven', box).click()
  } else {
    await nav('Uitgaven')
  }
  await kop('Uitgaven')
  await expect(p.locator('.release')).toHaveCount(1)
  await expect(p.getByText('Tag en alle drie bestanden teruggelezen').first()).toBeVisible()
  const zip = await download('Webpakket')
  const bewijs = await download('Uitgiftebewijs')
  const sbom = await download('SBOM')
  const doc = JSON.parse(bewijs)
  expect(doc.commit).toMatch(/^[a-f0-9]{40}$/)
  expect(doc.digest).toBe(som(zip))
  expect(JSON.parse(sbom).metadata.component.version).toBe(doc.commit)
  if (metProef) {
    expect(doc.browser).toMatchObject({
      commit: doc.commit,
      digest: doc.digest,
      recipe: 'pagina',
      playwright: '1.66.0',
      version: '160.0.8195.19',
    })
    expect(doc.browser.screens).toHaveLength(2)
    for (const [i, s] of doc.browser.screens.entries()) {
      expect(s).toMatchObject({ errors: 0, denied: 0, width: i ? 390 : 1280, height: i ? 844 : 800 })
      expect(s.checks).toEqual(['basis', 'ingeklapt', 'openen', 'sluiten', 'breedte', 'meldingen'])
      expect(s.sha256).toMatch(/^[a-f0-9]{64}$/)
    }
    if (fase === 'nieuw') writeFileSync(join(map, 'bewijs.json'), bewijs)
  }
  const kern = {
    commit: doc.commit,
    zip: som(zip),
    bewijs: som(bewijs),
    sbom: som(sbom),
    bytes: zip.length,
  }
  for (const [naam, inhoud] of Object.entries({ zip, bewijs, sbom })) {
    const doel = join(vergelijk, naam)
    if (fase === 'nieuw') writeFileSync(doel, inhoud, { flag: 'wx', mode: 0o600 })
    else expect(inhoud.equals(readFileSync(doel))).toBe(true)
  }
  if (fase === 'nieuw') {
    await foto(metProef ? '214-eerste-uitgave' : '176-eerste-uitgave')
    writeFileSync(bestand, JSON.stringify({ nieuw: kern }, null, 2) + '\n')
  } else {
    const vorige = JSON.parse(readFileSync(bestand, 'utf8'))
    expect(kern).toEqual(vorige.nieuw)
    if (fase === 'terug') {
      await knop('Open project').click()
      await kop(naam)
      await proef('/doel Maak een nieuwe uitnodiging voor de tweede leesavond')
      await foto(metProef ? '216-tweede-leesavond' : '177-tweede-leesavond')
      await nav('Runners')
      p.once('dialog', (d) => d.accept('Controle 01'))
      await knop('Koppeling intrekken', kaart('Controle 01')).click()
      await expect(kaart('Controle 01')).toContainText('Ingetrokken')
    }
    if (fase === 'opvolgers') {
      await knop('Open project').click()
      await kop(naam)
      await p
        .getByLabel('Opdracht', { exact: true })
        .fill('/doel Maak een uitnodiging voor de derde leesavond')
      await expect(knop('Start opdracht')).toBeDisabled()
      await expect(p.getByText('Beoordeel eerst de vorige versie', { exact: false })).toBeVisible()
      await foto('201-wacht-op-besluit')
      await knop('Vorige versie beoordelen').click()
      await knop('Weigeren', box).click()
      await box.locator('[name=reason]').fill('De tekst voor de tweede avond is inmiddels achterhaald.')
      await knop('Weigering bevestigen', box).click()
      await kop('Goedkeuringen')
      await expect(p.getByText('Geweigerd', { exact: true }).first()).toBeVisible()
      await nav('Projecten')
      await p.locator('.projectLink').filter({ hasText: naam }).click()
      await kop(naam)
      await expect(knop('Vorige versie beoordelen')).toHaveCount(0)
      await proef('/doel Maak een uitnodiging voor de derde leesavond')
      await foto('201-nieuwe-leesavond')
    }
    writeFileSync(bestand, JSON.stringify({ ...vorige, [fase]: kern }, null, 2) + '\n')
  }
  await knop('Afmelden').click()
  await expect(p.getByRole('heading', { name: 'Welkom terug' })).toBeVisible()
  expect(fouten).toEqual([])
  if (process.env.LDS_CI_DIR) bewaarBereik(await p.coverage.stopJSCoverage(), url, groep)
} finally {
  try {
    await controle?.stop()
  } finally {
    await browser.close()
  }
}
