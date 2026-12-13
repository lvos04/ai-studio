// Een echt gebruiksvoorbeeld in de uitgepakte lokale versie. Alleen bediening via de browser.
import { createRequire } from 'node:module'
import { join, resolve } from 'node:path'
import { pathToFileURL } from 'node:url'
import { readFileSync, writeFileSync, mkdirSync } from 'node:fs'
import { execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import assert from 'node:assert/strict'
const { chromium, expect } = createRequire(resolve('package.json'))('@playwright/test')
const { LDS_ORIGIN: origin, LDS_TEST_ROOT: root, LDS_LAB: lab, KETEN: k } = process.env
const [map, fase, uitgave] = process.argv.slice(2)
assert(lab === '1' && /^https:\/\/localhost:\d+$/.test(origin))
assert(
  (root.startsWith(k + '/tmp/praktijk-') || root === k + '/bekijken/Studio/.proef/werkplaats') &&
    root.endsWith('/.proef/werkplaats'),
)
assert(map.startsWith(k + '/logs/praktijk-') && /^[a-f0-9]{64}$/.test(uitgave))
assert(['maken', 'hervatten'].includes(fase))
const project = 'Reparatiecafé De Brug'
const runner = 'De Brug web'
const doel =
  'Houd per reparatie de datum, het werk, de minuten en de materiaalkosten bij. Tel de afgeronde klussen en zoek op voorwerp of onderdeel.'
const velden = [
  ['Voorwerp', 'tekst'],
  ['Werk', 'tekst'],
  ['Datum', 'datum'],
  ['Minuten', 'aantal'],
  ['Materiaal', 'bedrag'],
  ['Klaar', 'keuze'],
]
const regels = [
  ['Bureaulamp', 'Schakelaar vervangen', '2026-12-05', '35', '3.75', '1'],
  ['Kinderfiets', 'Achterlicht monteren', '2026-12-12', '20', '6.50', '0'],
  ['Koffiemolen', 'Kap reinigen', '2026-12-12', '15', '0.00', '1'],
  ['Jas', 'Rits herstellen', '2026-12-12', '25', '4.25', '0'],
]
const bijgewerkt = structuredClone(regels)
bijgewerkt[1] = ['Kinderfiets', 'Achterlicht monteren', '2026-12-12', '30', '6.50', '1']
const bestand = (n) => join(map, n)
const sha = (bytes) => createHash('sha256').update(bytes).digest('hex')
const dossier = { fase, uitgave, project, doel, velden, start: new Date().toISOString(), stappen: [] }
const browser = await chromium.launch({
  executablePath: process.env.LDS_CHROMIUM || undefined,
  args: [
    '--disable-dev-shm-usage',
    '--disable-sync',
    '--disable-background-networking',
    '--no-proxy-server',
  ],
})
const ctx = await browser.newContext({
  locale: 'nl-NL',
  timezoneId: 'Europe/Amsterdam',
  viewport: { width: 1440, height: 1010 },
  acceptDownloads: true,
  ignoreHTTPSErrors: true,
  serviceWorkers: 'block',
  reducedMotion: 'reduce',
})
ctx.setDefaultTimeout(15500)
const p = await ctx.newPage()
const problemen = []
const los = pathToFileURL(bestand('Reparatiecafe.html')).href
await ctx.route('**/*', (r) => {
  const u = new URL(r.request().url())
  if (u.origin === origin || u.href === los || ['blob:', 'data:', 'about:'].includes(u.protocol))
    return r.continue()
  problemen.push('extern verzoek')
  return r.abort()
})
const volg = (q) => q.on('pageerror', () => problemen.push('fout in schermcode'))
volg(p)
ctx.on('page', volg)
const knop = (t, w = p) => w.getByRole('button', { name: t, exact: true })
const ga = async (t) => p.getByRole('link', { name: t, exact: true }).click()
const kop = (t) => expect(p.getByRole('heading', { name: t, exact: true }).first()).toBeVisible()
const kies = (t, w = p) => w.getByLabel(t, { exact: true })
const vak = p.getByRole('dialog')
const wachten = async (q) => {
  await q.evaluate(() => document.fonts.ready)
  await expect(q.locator('input[type=password]:visible')).toHaveCount(0)
  await expect(q.locator('.toast:visible')).toHaveCount(0, { timeout: 13000 })
  await q.waitForTimeout(300)
  expect(await q.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1)).toBe(true)
}
mkdirSync(bestand('beelden'), { recursive: true })
async function beeld(naam, q = p, volledig = false) {
  await wachten(q)
  await q.screenshot({
    path: bestand('beelden/' + naam + '.png'),
    animations: 'disabled',
    fullPage: volledig,
    mask: [q.getByText(/\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b/)],
    maskColor: '#173446',
  })
}
function gemeten(n, tekst) {
  const id = 'M' + String(n).padStart(2, '0')
  dossier.stappen.push({ id, tekst, utc: new Date().toISOString() })
  console.log(id, tekst)
}
async function download(naam) {
  const d = p.waitForEvent('download')
  await p.getByRole('link', { name: naam, exact: true }).first().click()
  const item = await d
  assert.equal(await item.failure(), null)
  return readFileSync(await item.path())
}
const naarProject = async () => {
  await ga('Projecten')
  await p.locator('.projectLink').filter({ hasText: project }).click()
  await kop(project)
}
const invoeren = async (w, r) => {
  for (const [i, [label, kind]] of velden.entries()) {
    if (kind === 'keuze') await kies(label, w).setChecked(r[i] === '1')
    else if (kind === 'bedrag') await w.getByLabel('Materiaal').fill(r[i])
    else await kies(label, w).fill(r[i])
  }
}
const regelsVan = (w) => w.locator('#regels>li')
const totaal = async (w, minuten, euro, aantal) => {
  const som = w.locator('#som')
  await expect(som.locator('li').filter({ hasText: 'Minuten' }).locator('b')).toHaveText(minuten)
  await expect(som.locator('li').filter({ hasText: 'Materiaal' }).locator('b')).toContainText(euro)
  await expect(som.locator('li').filter({ hasText: 'Klaar' }).locator('b')).toHaveText(aantal)
}
const controleer = async (w) => {
  const rijen = regelsVan(w)
  await expect(rijen).toHaveCount(4)
  for (const r of bijgewerkt) {
    const regel = rijen.filter({ hasText: r[0] })
    await expect(regel).toContainText(r[1])
    await expect(regel).toContainText(r[2].split('-').reverse().join('-'))
    await expect(regel).toContainText(r[5] === '1' ? 'Ja' : 'Nee')
  }
  await totaal(w, '105', '14,50', '3 van 4')
}
async function vulProef(w) {
  const lijst = regelsVan(w)
  await expect(lijst).toHaveCount(0)
  const eerste = [...regels[0]]
  eerste[3] = '2.5'
  await invoeren(w, eerste)
  await knop('Regel toevoegen', w).click()
  await expect(lijst).toHaveCount(0)
  await expect(w.locator('#status')).toContainText('Minuten')
  gemeten(4, 'Een onjuist aantal minuten werd geweigerd. De lijst bleef leeg.')
  for (const [i, r] of regels.entries()) {
    await invoeren(w, r)
    if (i === 1) await kies('Voorwerp', w).press('Enter')
    else await knop('Regel toevoegen', w).click()
    await expect(lijst).toHaveCount(i + 1)
  }
  await totaal(w, '95', '14,50', '2 van 4')
  const zoek = w.getByRole('searchbox')
  await zoek.fill('ACHTERLICHT')
  await expect(lijst).toHaveCount(1)
  await expect(lijst).toContainText('Kinderfiets')
  await totaal(w, '20', '6,50', '0 van 1')
  await beeld('05-filter')
  gemeten(
    5,
    'Vier reparaties toegevoegd en de zoekresultaten inclusief de gefilterde totalen gecontroleerd.',
  )
  await knop('Bewerk', w).click()
  await kies('Minuten', w).fill('30')
  await kies('Klaar', w).check()
  await knop('Wijziging opslaan', w).click()
  await expect(zoek).toHaveValue('')
  await controleer(w)
  await beeld('06-gebruik')
  gemeten(6, 'Kinderfiets afgerond. Vier reparaties, drie klaar, 105 minuten en € 14,50 aan materiaal.')
  await w.locator('#kopie summary').click()
  await knop('Kopie maken', w).click()
  const kopie = await w.locator('#gegevens').inputValue()
  const d = JSON.parse(kopie)
  assert.deepEqual(d, { versie: 1, velden, regels: bijgewerkt })
  writeFileSync(bestand('Reparaties.json'), kopie + '\n')
  const ander = structuredClone(d)
  ander.regels[3][2] = '2026-02-31'
  await w.locator('#gegevens').fill(JSON.stringify(ander))
  await knop('Regels inlezen', w).click()
  await expect(w.locator('#uitkomst')).toContainText('Geen regels toegevoegd')
  await controleer(w)
  await w.locator('#kopie summary').click()
  gemeten(7, 'De tekstkopie opgeslagen en een ongeldige datum zonder gedeeltelijke import geweigerd.')
}
async function bouw() {
  await ga('Projecten')
  await knop('Nieuw project', p.locator('header')).click()
  await knop('Sjabloon', vak).click()
  await vak.getByRole('combobox', { name: 'Projectsjabloon' }).selectOption('bijdragen-v1')
  await vak.getByLabel('Projectnaam').fill(project)
  await vak.getByRole('checkbox').check()
  await beeld('01-project')
  await knop('Project maken', vak).click()
  await kop(project)
  await expect(p.getByText('Gesynchroniseerd', { exact: true }).first()).toBeVisible({ timeout: 22000 })
  await knop('Runner maken', p.locator('.compose')).click()
  await vak.locator('[name=name]').fill(runner)
  await vak.getByRole('checkbox').check()
  await knop('Runner aanmaken', vak).click()
  await expect(vak).toHaveCount(0)
  await ga('Runners')
  await expect(p.locator('.resource').filter({ hasText: runner }).first()).toContainText('Beschikbaar', {
    timeout: 26000,
  })
  await naarProject()
  gemeten(
    1,
    'Webproject vanuit een sjabloon gemaakt, gesynchroniseerd en aan een beschikbare runner gekoppeld.',
  )
  await expect(kies('Bouwrecept')).toHaveValue('register')
  for (const [i, [naam, type]] of velden.entries()) {
    if (i > 2) await knop('Veld toevoegen').click()
    await kies('Naam van veld ' + (i + 1)).fill(naam)
    if (i > 0) await kies('Soort veld ' + (i + 1)).selectOption(type)
  }
  await kies('Opdracht').fill('/doel ' + doel)
  await p.locator('.compose details > summary').click()
  await p.getByLabel('Automatische browserproef vereisen').check()
  await p.locator('.compose details > summary').click()
  const voorstel = p.waitForResponse((r) => r.url().endsWith('/v1/goals/proposal') && r.status() === 200)
  await knop('Bekijk voorstel').click()
  const plan = await (await voorstel).json()
  dossier.plan = plan.sha256
  assert.match(dossier.plan, /^[0-9a-f]{64}$/)
  for (const [naam] of velden) await expect(vak).toContainText(naam)
  await beeld('02-voorstel')
  await knop('Start volgens plan', vak).click()
  await expect(p.locator('.pipeline')).toHaveCount(1)
  gemeten(
    2,
    'De opdracht met zes eigen velden en verplichte browsercontrole als voorstel bekeken en gestart.',
  )
  const bewijs = p.getByRole('region', { name: 'Browserbewijs' })
  await expect(bewijs).toBeVisible({ timeout: 90000 })
  for (const maat of ['1280 × 800', '390 × 844'])
    await expect(bewijs).toContainText(maat + ' · 13 controles')
  await expect(p.locator('.pipeline')).toContainText('5 van 5 stappen', { timeout: 30000 })
  await bewijs.scrollIntoViewIfNeeded()
  await beeld('03-controles')
  const rapport = await download('Projectrapport')
  assert(rapport.includes(dossier.plan))
  writeFileSync(bestand('Projectrapport.html'), rapport)
  gemeten(
    3,
    'Vijf stappen doorlopen, dertien browsercontroles per schermmaat en het projectrapport teruggelezen.',
  )
  await knop('Bekijk preview').click()
  const app = p.frameLocator('iframe')
  await expect(app.getByRole('heading', { name: project })).toBeVisible()
  await beeld('04-preview')
  await vulProef(app)
  await knop('Beoordelen').click({ timeout: 19000 })
  await expect(vak).toContainText('26 controles op twee breedtes')
  await vak
    .locator('[name=reason]')
    .fill(
      'Vier reparaties verwerkt. Afgeronde klussen, minuten, materialen, datums en de invoercontrole zijn nagekeken.',
    )
  for (const c of await vak.getByRole('checkbox').all()) await c.check()
  await beeld('07-beoordeling')
  await knop('Proefversie vrijgeven', vak).click()
  await kop('Uitgaven')
  await expect(p.locator('.release')).toContainText('Tag en alle drie bestanden teruggelezen', {
    timeout: 27000,
  })
  const doc = await download('Uitgiftebewijs')
  const archief = await download('Webpakket')
  const uit = JSON.parse(doc)
  assert.deepEqual(
    uit.fields,
    velden.map(([label, kind]) => ({ label, kind })),
  )
  assert.equal(uit.proposal.sha256, dossier.plan)
  assert.equal(uit.digest, sha(archief))
  assert.equal(uit.browser.commit, uit.commit)
  assert.equal(uit.browser.digest, uit.digest)
  assert.deepEqual(
    uit.browser.screens.map((s) => s.checks.length),
    [13, 13],
  )
  writeFileSync(bestand('Uitgiftebewijs.json'), doc)
  writeFileSync(bestand('Reparatiecafe.zip'), archief)
  const html = execFileSync(
    'python3',
    [
      '-c',
      'import sys,zipfile,io; z=zipfile.ZipFile(io.BytesIO(sys.stdin.buffer.read())); assert z.getinfo("index.html").file_size<1000000; sys.stdout.buffer.write(z.read("index.html"))',
    ],
    { input: archief },
  )
  writeFileSync(bestand('Reparatiecafe.html'), html)
  await beeld('08-uitgave')
  gemeten(
    8,
    'Geteste versie met reden vrijgegeven. Velden, plan, broncommit, browsercontrole en de SHA-256 van het webpakket kloppen.',
  )
}
async function zelfstandig() {
  const q = await ctx.newPage()
  await q.goto(los)
  const rijen = regelsVan(q)
  await expect(q.getByRole('heading', { name: project })).toBeVisible()
  await expect(rijen).toHaveCount(0)
  const kopie = readFileSync(bestand('Reparaties.json'), 'utf8')
  const importeer = async () => {
    await q.locator('#kopie summary').click()
    await q.getByLabel('Kopie uit bestand kiezen').setInputFiles(bestand('Reparaties.json'))
    await expect(q.locator('#uitkomst')).toContainText('Kopie gecontroleerd (4)')
    await expect(q.locator('#gegevens')).toHaveValue(kopie)
    await expect(rijen).toHaveCount(0)
    await knop('Regels inlezen', q).click()
    await expect(q.locator('#uitkomst')).toContainText('toegevoegd aan de lijst (4)')
    await expect(q.getByLabel('Kopie uit bestand kiezen')).toHaveValue('')
    await controleer(q)
    const ophalen = q.waitForEvent('download')
    await knop('Download JSON', q).click()
    const lokaal = await ophalen
    assert.equal(lokaal.suggestedFilename(), 'lijst.json')
    assert(readFileSync(await lokaal.path()).equals(readFileSync(bestand('Reparaties.json'))))
    await q.locator('#kopie summary').click()
  }
  await importeer()
  await q.evaluate(() => scrollTo(0, 0))
  await beeld('09-zelfstandig', q, true)
  await q.setViewportSize({ width: 390, height: 844 })
  await q.getByRole('searchbox').fill('Rits')
  await expect(rijen).toHaveCount(1)
  await totaal(q, '25', '4,25', '0 van 1')
  await beeld('10-mobiel', q, true)
  await knop('Verwijder', q).click()
  await expect(q.locator('.vraag')).toContainText('Jas')
  await knop('Ja, verwijder', q).click()
  await q.getByRole('searchbox').clear()
  await expect(rijen).toHaveCount(3)
  await totaal(q, '80', '10,25', '3 van 3')
  await q.reload()
  await expect(rijen).toHaveCount(0)
  await importeer()
  await q.close()
  gemeten(
    9,
    'Het webpakket los geopend, de JSON-kopie als bestand gekozen, opnieuw gedownload en op telefoonbreedte gezocht, verwijderd, herladen en alles teruggezet.',
  )
}
async function hervat() {
  const eerste = JSON.parse(readFileSync(bestand('maken.json')))
  assert.equal(eerste.uitgave, uitgave)
  await naarProject()
  await knop('Git').click()
  await expect(p.locator('body')).toContainText('directe push geblokkeerd')
  const versie = p.locator('.resource').filter({ hasText: 'Taakversie' }).locator('.commit')
  await expect(versie).toHaveAttribute('title', eerste.commit)
  await expect(versie).toHaveText(eerste.commit.slice(0, 8))
  await beeld('11-versiebeheer')
  await knop('Preview').click()
  const app = p.frameLocator('iframe')
  await expect(app.getByRole('heading', { name: project })).toBeVisible()
  await expect(regelsVan(app)).toHaveCount(0)
  await app.locator('#kopie summary').click()
  await expect(knop('Download JSON', app)).toHaveCount(0)
  await app.getByLabel('Kopie uit bestand kiezen').setInputFiles(bestand('Reparaties.json'))
  await expect(app.locator('#uitkomst')).toContainText('Kopie gecontroleerd (4)')
  await expect(regelsVan(app)).toHaveCount(0)
  await knop('Regels inlezen', app).click()
  await controleer(app)
  await app.locator('#kopie summary').click()
  await beeld('12-teruggezet')
  gemeten(
    10,
    'Na de tweede start het project, de taakversie en de preview geopend. De vier reparaties opnieuw uit de kopie ingelezen.',
  )
  await ga('Uitgaven')
  await expect(p.locator('.release')).toHaveCount(1)
  for (const [label, naam] of [
    ['Webpakket', 'Reparatiecafe.zip'],
    ['Uitgiftebewijs', 'Uitgiftebewijs.json'],
  ]) {
    assert((await download(label)).equals(readFileSync(bestand(naam))))
  }
  await ga('Runners')
  await expect(p.locator('.resource').filter({ hasText: runner }).first()).toContainText('Beschikbaar', {
    timeout: 25000,
  })
  await naarProject()
  await knop('Taakbord').click()
  await beeld('13-taakbord')
  dossier.plan = eerste.plan
  gemeten(
    11,
    'Na hervatten bleven de runner, de goedgekeurde versie en de bytes van het webpakket en uitgiftebewijs gelijk.',
  )
}
try {
  await p.goto(origin)
  await p.locator('[name=login]').fill('beheer')
  await p.locator('[name=password]').fill(readFileSync(join(root, 'aanmelding'), 'utf8').trim())
  await knop('Aanmelden').click()
  await kop('Overzicht')
  if (fase === 'maken') {
    await bouw()
    await zelfstandig()
  } else await hervat()
  const doc = JSON.parse(readFileSync(bestand('Uitgiftebewijs.json')))
  assert.equal(sha(readFileSync(bestand('Reparatiecafe.zip'))), doc.digest)
  assert.equal(dossier.plan, doc.proposal.sha256)
  dossier.commit = doc.commit
  dossier.pakket = doc.digest
  dossier.bestanden = Object.fromEntries(
    [
      'Reparatiecafe.zip',
      'Uitgiftebewijs.json',
      'Reparatiecafe.html',
      'Projectrapport.html',
      'Reparaties.json',
    ].map((n) => [n, sha(readFileSync(bestand(n)))]),
  )
  assert.deepEqual(problemen, [])
  dossier.einde = new Date().toISOString()
  writeFileSync(bestand(fase + '.json'), JSON.stringify(dossier, null, 2) + '\n')
} finally {
  await ctx.close()
  await browser.close()
}
