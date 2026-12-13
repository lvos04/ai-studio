// Start telkens een nieuw lokaal proces. Alleen de vensterstarter verschilt op Windows.
import { chromium, expect } from '@playwright/test'
import { spawn } from 'node:child_process'
import { createHash, randomBytes } from 'node:crypto'
import { once } from 'node:events'
import { readFile, writeFile } from 'node:fs/promises'
import { join } from 'node:path'

const wine = process.argv[2] === '--wine-proef'
if (wine && (process.env.KETEN !== '/werk' || process.env.WINEPREFIX !== '/werk/venster'))
  throw Error('Alleen in de eigen simulator')
const basis = process.env.KETEN
const dir = join(basis, 'windows')
const stappen = []
const registreer = (id, duiding) => {
  stappen.push({ id, duiding })
  if (!wine) console.log(id, 'PASS', duiding)
  else console.log('Herhaald in Wine', id)
}
const nieuw = () => randomBytes(22).toString('base64url')
const sha = (data) => createHash('sha256').update(data).digest('hex')
const browser = await chromium.launch({
  executablePath: process.env.LDS_CHROMIUM,
  args: ['--disable-background-networking'],
})
const sessies = new Set()
const fouten = []
const geheim = nieuw()
const problemen = []
async function open() {
  const proces = spawn(
    wine ? '/usr/lib/x86_64-linux-gnu/wine/wine' : join(basis, 'bin', 'lds-media'),
    wine
      ? ['/werk/venster/drive_c/users/proef/AppData/Local/Leon/MediaProef/MediaProef.exe', '-browserproef']
      : ['-browserproef'],
    {
      stdio: ['ignore', 'pipe', 'pipe'],
    },
  )
  sessies.add(proces)
  const gestopt = once(proces, 'exit')
  const [regel] = await Promise.race([
    once(proces.stdout, 'data'),
    gestopt.then(() => {
      throw Error('Geen venster ontvangen')
    }),
  ])
  const url = new URL(JSON.parse(regel.toString()).url)
  if (url.protocol !== 'http:' || url.hostname !== 'localhost' || !url.port || url.hash.length !== 44)
    throw Error('Onverwachte startpagina')
  const p = await browser.newPage({ locale: 'nl-NL', viewport: { width: 1040, height: 940 } })
  p.on('pageerror', () => fouten.push('browserfout'))
  await p.route('**/*', (route) => {
    if (new URL(route.request().url()).origin !== url.origin) {
      problemen.push('verzoek buiten het proefproces')
      return route.abort()
    }
    return route.continue()
  })
  // De startcode mag ook bij een navigatiefout niet in een rapport terechtkomen.
  try {
    await p.goto(url.href)
  } catch {
    throw Error('Lokale proefpagina niet bereikbaar')
  }
  expect(p.url() === url.origin + '/').toBe(true)
  const button = (name) => p.getByRole('button', { name, exact: true })
  const click = async (name) => button(name).click()
  const bestand = async (id, name, buffer) =>
    p.locator('#' + id).setInputFiles({ name, buffer, mimeType: 'application/octet-stream' })
  const foto = async (naam) =>
    p.screenshot({
      path: join(dir, naam + '.png'),
      fullPage: true,
      maskColor: '#243b43',
      mask: [p.locator('#phrase')],
    })
  const ontvang = async (knop, naam) => {
    const [download] = await Promise.all([p.waitForEvent('download'), click(knop)])
    expect(download.suggestedFilename()).toBe(naam)
    const bytes = await readFile(await download.path())
    await download.delete()
    return bytes
  }
  async function stop() {
    await click('Proef sluiten')
    await expect(p.getByRole('heading', { name: 'Proef afgesloten' })).toBeVisible()
    await p.close()
    expect((await gestopt)[0]).toBe(0)
    sessies.delete(proces)
  }
  const voer = () => click('Proefcontrole uitvoeren')
  const vul = async (tekst) => p.locator('#phrase').fill(tekst)
  const status = (tekst) => expect(p.getByRole('status')).toContainText(tekst)
  return { p, button, click, bestand, foto, ontvang, stop, voer, vul, status }
}
try {
  const a = await open()
  await expect(a.button('Proefcontrole uitvoeren')).toBeDisabled()
  await a.click('Herstellen')
  await a.click('Back-up maken')
  const proef = await a.ontvang('Voorbeeld downloaden', 'proefset.json')
  const f = JSON.parse(proef)
  expect(f.synthetisch).toBe(true)
  await a.bestand('file', 'ongeldig.json', Buffer.from('{}'))
  await a.voer()
  await expect(a.p.getByRole('alert')).toContainText('geen geldige')
  await a.bestand(
    'file',
    'strijdig.json',
    Buffer.from(
      JSON.stringify({ ...f, mediaguard: [...f.mediaguard, { titel: 'titel-2', doel: 'item-7' }] }),
    ),
  )
  await a.voer()
  await expect(a.p.getByRole('alert')).toContainText('Tegenstrijdige')
  await a.bestand('file', 'proefset.json', proef)
  await a.voer()
  await expect(a.p.locator('#details')).toContainText('6 unieke vermeldingen')
  await expect(a.p.locator('#stats b')).toHaveText(['2', '2', '2', '3'])
  const controle = await a.p.locator('#digest').innerText()
  expect(controle).toMatch(/^[a-f0-9]{64}$/)
  await a.foto('01-proefcontrole')
  registreer('F66', 'Voorbeeld, invoercontrole, conflict en ontdubbeling van drie soorten gegevens')
  const bewaren = 'Versleutelde back-up downloaden'
  await a.vul('kort')
  await expect(a.button(bewaren)).toBeDisabled()
  await a.vul(geheim)
  const archief = await a.ontvang(bewaren, 'mediaproef.lds')
  expect(archief.includes('watch_history')).toBe(false)
  expect(archief.includes('titel-')).toBe(false)
  await a.voer()
  await a.vul(geheim)
  const tweede = await a.ontvang(bewaren, 'mediaproef.lds')
  expect(sha(archief)).not.toBe(sha(tweede))
  await a.click('Herstellen')
  await a.bestand('file', 'mediaproef.lds', archief)
  await a.vul(nieuw())
  await a.voer()
  await expect(a.p.getByRole('alert')).toContainText('Controleer de wachtzin')
  await a.vul(geheim)
  await a.voer()
  await a.status('vanaf 0 van 6')
  const deel = await a.ontvang('Herstel starten', 'tussenstand.deel')
  await a.status('3 van 6 verwerkt')
  expect(deel.includes('titel-')).toBe(false)
  await a.foto('02-tussenstand')
  await a.stop()
  registreer(
    'F67',
    'Twee onafhankelijke archieven, verkeerde wachtzin geweigerd, onderbroken na drie van zes',
  )
  const b = await open()
  await b.click('Herstellen')
  await b.bestand('file', 'tweede.lds', tweede)
  await b.bestand('resume', 'tussenstand.deel', deel)
  await b.vul(geheim)
  await b.voer()
  await expect(b.p.getByRole('alert')).toContainText('hervatbestand')
  await b.bestand('file', 'mediaproef.lds', archief)
  await b.voer()
  await b.status('vanaf 3 van 6')
  await b.foto('03-hervatten')
  const klaar = await b.ontvang('Herstel afronden', 'hersteld.json')
  expect(sha(klaar)).toBe(controle)
  const terug = JSON.parse(klaar)
  expect(terug.watch_history).toHaveLength(2)
  expect(terug.watch_history[0].seconden).toBe(224)
  expect(terug.seerr).toHaveLength(2)
  expect(terug.mediaguard).toHaveLength(2)
  registreer(
    'F68',
    'Nieuwe sessie weigert een verwisseling en hervat het juiste archief met de laatste kijkstand',
  )
  await b.click('Herstellen')
  await b.bestand('file', 'archief.lds', archief)
  await b.vul(geheim)
  await b.voer()
  await b.status('vanaf 0 van 6')
  await b.ontvang('Herstel starten', 'tussenstand.deel')
  const meteen = await b.ontvang('Herstel afronden', 'hersteld.json')
  expect(sha(meteen)).toBe(controle)
  await b.status('Controlegetal bevestigd')
  await b.stop()
  expect([...fouten, ...problemen]).toEqual([])
  registreer(
    'F69',
    'Herstel in één sessie levert dezelfde inhoud. Beide processen via de interface gestopt',
  )
  await writeFile(
    join(dir, 'functies.json'),
    JSON.stringify(
      {
        platform: wine ? 'Windows-programma in Wine' : 'Linux, gedeelde logica en venster',
        exe_sha256: sha(
          await readFile(
            wine
              ? '/werk/venster/drive_c/users/proef/AppData/Local/Leon/MediaProef/MediaProef.exe'
              : join(dir, 'MediaProef.exe'),
          ),
        ),
        browser: browser.version(),
        controle,
        stappen,
        niet_gecontroleerd: ['Windows-vensterstarter', 'Installatie op Windows'],
      },
      null,
      2,
    ) + '\n',
  )
} finally {
  for (const proc of sessies) if (proc.exitCode === null) proc.kill()
  await browser.close()
}
