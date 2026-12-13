import { chromium, expect as browserExpect } from '@playwright/test'
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs'
import { createHash } from 'node:crypto'
import { join } from 'node:path'

// Een gekoppelde worker meldt zich elke acht seconden, ook bij een nieuwe runner.
const expect = browserExpect.configure({ timeout: 18000 })
const [, , url, pad, fase, vergelijk] = process.argv
if (!/^https:\/\/localhost:\d+$/.test(url) || !['nieuw', 'terug', 'ingetrokken'].includes(fase))
  throw Error('Alleen de eigen Studio met vaste lokale poorten is toegestaan')
const map = join(process.env.KETEN, 'logs', 'bewaren')
mkdirSync(map, { recursive: true })
const bestand = join(map, 'meting.json')
const som = (inhoud) => createHash('sha256').update(inhoud).digest('hex')
const browser = await chromium.launch({
  executablePath: process.env.LDS_CHROMIUM || undefined,
  args: ['--disable-background-networking', '--disable-sync', '--no-default-browser-check'],
})
const naam = 'Leesclub'
try {
  const p = await browser.newPage({
    ignoreHTTPSErrors: true,
    locale: 'nl-NL',
    viewport: { width: 1440, height: 960 },
  })
  p.setDefaultTimeout(18000)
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
  for (const rol of ['Bouw 01', 'Ontwerp 01', 'Controle 01']) {
    const kaartje = kaart(rol)
    await expect(kaartje).toHaveCount(1)
    const weg = fase === 'ingetrokken' && rol === 'Controle 01'
    await expect(kaartje).toContainText(weg ? 'Ingetrokken' : 'Beschikbaar', { timeout: 20000 })
    await expect(knop('Koppeling intrekken', kaartje)).toHaveCount(weg ? 0 : 1)
  }
  if (fase === 'ingetrokken') {
    await foto('178-ingetrokken')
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
    await p.getByLabel('Opdracht', { exact: true }).fill(opdracht)
    await p.getByLabel('Bouwrecept').selectOption('pagina')
    await knop('Start opdracht').click()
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
    await foto('176-eerste-uitgave')
    writeFileSync(bestand, JSON.stringify({ nieuw: kern }, null, 2) + '\n')
  } else {
    const vorige = JSON.parse(readFileSync(bestand, 'utf8'))
    expect(kern).toEqual(vorige.nieuw)
    if (fase === 'terug') {
      await knop('Open project').click()
      await kop(naam)
      await proef('/doel Maak een nieuwe uitnodiging voor de tweede leesavond')
      await foto('177-tweede-leesavond')
      await nav('Runners')
      p.once('dialog', (d) => d.accept('Controle 01'))
      await knop('Koppeling intrekken', kaart('Controle 01')).click()
      await expect(kaart('Controle 01')).toContainText('Ingetrokken')
    }
    writeFileSync(bestand, JSON.stringify({ ...vorige, [fase]: kern }, null, 2) + '\n')
  }
  await knop('Afmelden').click()
  await expect(p.getByRole('heading', { name: 'Welkom terug' })).toBeVisible()
  expect(fouten).toEqual([])
} finally {
  await browser.close()
}
