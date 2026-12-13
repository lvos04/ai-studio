// Playwright bedient uitsluitend de drie testnamen in de lege netwerknaamruimte.
import { chromium, expect } from '@playwright/test'
import assert from 'node:assert/strict'
import {
  existsSync,
  readFileSync,
  renameSync,
  writeFileSync,
  rmSync,
  appendFileSync,
  mkdirSync,
} from 'node:fs'
import { setTimeout as pauze } from 'node:timers/promises'
import { randomBytes } from 'node:crypto'
import { networkInterfaces } from 'node:os'
import { join } from 'node:path'

assert.equal(process.cwd(), '/lab')
assert.equal(readFileSync('omgeving', 'utf8'), 'lds.lokale.app-proef/v1\n')
assert.deepEqual(Object.keys(networkInterfaces()), ['lo'])
const uit = 'uitwisseling'
const vraag = join(uit, 'opdracht.json')
const antwoord = join(uit, 'antwoord.json')
const klaar = join(uit, 'beschikbaar')
const stop = join(uit, 'stop')
const profiel = JSON.parse(readFileSync('voorraad/keuze.json', 'utf8'))
const netwerk = JSON.parse(readFileSync('privaat/segment.json', 'utf8'))
const nas = 'http://nas.invalid:10880'
const tls = 'https://nas.invalid:10443'
const studio = 'https://studio.invalid:8443'
const web = 'http://webapp.invalid:18080'
const toegestaan = [nas, tls, studio, web]
const namen = new Set(['nas.invalid', 'studio.invalid', 'webapp.invalid'])
const privaat = new Set()
function geheim(naam) {
  assert.match(naam, /^[a-z-]+$/)
  const pad = 'privaat/' + naam + '.priv'
  if (!existsSync(pad)) {
    const s =
      randomBytes(22).toString('base64url') +
      randomBytes(3).toString('hex') +
      String.fromCharCode(65 + (randomBytes(1)[0] % 26)) +
      String.fromCharCode(97 + (randomBytes(1)[0] % 26)) +
      String(1 + (randomBytes(1)[0] % 9)) +
      '!'
    writeFileSync(pad, s, { flag: 'wx', mode: 0o600 })
  }
  const s = readFileSync(pad, 'utf8').trim()
  privaat.add(s)
  return s
}
const bescherm = (x) => {
  privaat.add(x)
  return x
}
const schoon = (tekst) => {
  let s = String(tekst)
  for (const x of privaat) if (x) s = s.split(x).join('[afgeschermd]')
  return s
    .replace(/\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b/g, '[lokaal]')
    .replace(/[a-zA-Z0-9+=_/.-]{32,}/g, '[afgeschermd]')
    .replace(/\x1b\[[\d;]*m/g, '')
    .replace(/([a-f0-9]{1,4}:){2,}[a-f0-9:]+/gi, '[lokaal]')
}
function bewijs(naam, extra = {}) {
  assert.match(naam, /^[a-z0-9-]{2,52}$/)
  const regel = { stap: naam, utc: new Date().toISOString(), ...extra }
  assert.equal(schoon(JSON.stringify({ naam, extra })), JSON.stringify({ naam, extra }))
  appendFileSync('meting/handelingen.jsonl', JSON.stringify(regel) + '\n')
}
mkdirSync('meting/beelden', { recursive: true })
const ctx = await chromium.launchPersistentContext('/lab/client', {
  executablePath: process.env.LDS_CHROMIUM,
  headless: true,
  locale: 'en-US',
  timezoneId: 'Europe/Amsterdam',
  viewport: { width: 1480, height: 1000 },
  acceptDownloads: true,
  downloadsPath: '/lab/privaat/downloads',
  ignoreHTTPSErrors: true,
  serviceWorkers: 'block',
  reducedMotion: 'reduce',
  args: [
    '--disable-dev-shm-usage',
    '--disable-background-networking',
    '--disable-default-apps',
    '--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE nas.invalid, EXCLUDE studio.invalid, EXCLUDE webapp.invalid',
  ],
})
ctx.setDefaultTimeout(7500)
ctx.setDefaultNavigationTimeout(21000)
const pagina = ctx.pages()[0] || (await ctx.newPage())
const ervaring = { naam: 'nas', bewerking: [], bezoek: [], fouten: [], geweigerd: 0, tab: { nas: pagina } }
await ctx.route('**/*', (r) => {
  const doel = new URL(r.request().url())
  if (toegestaan.includes(doel.origin) || ['blob:', 'data:', 'about:'].includes(doel.protocol))
    return r.continue()
  ervaring.geweigerd++
  return r.abort()
})
const gevolgd = new Set()
function volg(p) {
  if (gevolgd.has(p)) return
  gevolgd.add(p)
  p.on('pageerror', (e) => ervaring.fouten.push(schoon(e.message).slice(0, 120)))
  p.on('websocket', (s) => {
    if (!namen.has(new URL(s.url()).hostname)) {
      ervaring.geweigerd++
      return
    }
    s.on('framesent', (f) => {
      if (typeof f.payload !== 'string') return
      let m
      try {
        m = JSON.parse(f.payload)
      } catch {
        return
      }
      if (
        [
          'pool.create',
          'docker.update',
          'app.create',
          'app.update',
          'app.delete',
          'app.start',
          'app.stop',
          'app.redeploy',
          'app.rollback',
          'system.shutdown',
          'system.reboot',
          'catalog.sync',
          'certificate.create',
          'network.configuration.update',
        ].includes(m.method)
      ) {
        const stap = { methode: m.method }
        if (m.method.startsWith('app.')) {
          const par = m.params || []
          const values = (par[1] || par[0])?.values
          const naam = typeof par[0] === 'string' ? par[0] : par[0]?.app_name
          const naamKeuze = Object.keys(profiel).find((k) => profiel[k].app_name === naam)
          stap.app = naamKeuze ? (naamKeuze.startsWith('web') ? 'webapp' : 'studio') : 'overig'
          if (values?.image) {
            const k = Object.keys(profiel).find(
              (k) =>
                profiel[k].tag === values.image.tag && profiel[k].repository === values.image.repository,
            )
            stap.keuze = k || 'afwijking'
            stap.privileged = !!values.privileged
            stap.host_network = !!values.host_network
            stap.apparaten = values.devices?.length
            stap.opslag = values.storage?.length
            stap.poorten = values.ports?.length
          }
        }
        ervaring.bewerking.push(stap)
        try {
          bewijs('verzoek-webinterface', stap)
        } catch {
          ervaring.fouten.push('Controleer de meting van de geselecteerde handeling')
        }
      }
    })
  })
}
volg(pagina)
ctx.on('page', volg)
const tab = async (naam) => {
  assert(['nas', 'studio', 'webapp'].includes(naam))
  let p = ervaring.tab[naam]
  if (!p || p.isClosed()) {
    p = await ctx.newPage()
    ervaring.tab[naam] = p
  }
  ervaring.naam = naam
  return p
}
const beeld = async (p, naam, mask = [], opties = {}) => {
  assert.match(naam, /^[a-z0-9-]{2,52}$/)
  const extra = mask.map((m) => (typeof m === 'string' ? p.locator(m) : m))
  const lokaal = p.getByText(/\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b/)
  const verberg = p.locator('input[type="password"]:visible,ix-terminal:visible,.xterm:visible')
  await p.screenshot({
    path: 'meting/beelden/' + naam + '.png',
    animations: 'disabled',
    mask: [lokaal, p.getByText(/^tcp:\/\//), verberg, ...extra],
    maskColor: '#213e45',
    ...opties,
  })
  bewijs('beeld', { naam })
}
function schrijf(pad, inhoud) {
  writeFileSync(pad + '.nieuw', JSON.stringify(inhoud), { mode: 0o600 })
  renameSync(pad + '.nieuw', pad)
}
const omgeving = {
  pagina,
  ctx,
  tab,
  nas,
  tls,
  studio,
  web,
  ervaring,
  profiel,
  netwerk,
  bescherm,
  geheim,
  beeld,
  bewijs,
  expect,
  assert,
  pauze,
  lees: readFileSync,
}
schrijf(klaar, { actief: true })
try {
  while (!existsSync(stop)) {
    if (!existsSync(vraag)) {
      await pauze(140)
      continue
    }
    const indata = JSON.parse(readFileSync(vraag, 'utf8'))
    rmSync(vraag)
    assert.match(indata.nummer, /^[a-f0-9]{10}$/)
    assert.match(indata.stap, /^[a-z0-9-]{2,49}$/)
    const start = Date.now()
    const taak = { nummer: indata.nummer, stap: indata.stap, ok: false }
    try {
      const stap = await import('./stap.mjs')
      const antwoord = await stap.doe({ ...omgeving, actief: ervaring.tab[ervaring.naam] }, indata.stap)
      taak.ok = true
      taak.resultaat = schoon(
        typeof antwoord === 'string' ? antwoord : JSON.stringify(antwoord ?? 'uitgevoerd'),
      ).slice(0, 5000)
    } catch (e) {
      taak.resultaat = schoon(e.stack || e.name || 'onbekende fout').slice(0, 1500)
    }
    taak.duur_ms = Date.now() - start
    taak.tab = ervaring.naam
    schrijf(antwoord, taak)
  }
} finally {
  rmSync(klaar, { force: true })
  await ctx.close()
}
