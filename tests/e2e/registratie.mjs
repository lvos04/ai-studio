// In het interne Docker-lab heeft de app geen gepubliceerde netwerkpoort.
// Geef uitsluitend de TLS-bytes voor deze zelf gemaakte instantie door.
import { bewaarBereik } from './bereik.mjs'
import { chromium, expect } from '@playwright/test'
import { createServer } from 'node:net'
import { lookup } from 'node:dns/promises'
import { execFileSync, spawn } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { once } from 'node:events'

const { cid, owner, login, password } = JSON.parse(readFileSync(0, 'utf8'))
if (!/^[a-f0-9]{64}$/.test(cid) || !/^lds-proef-[a-f0-9]{14}$/.test(owner))
  throw Error('Alleen een eigen testcontainer is toegestaan')
const inspected = JSON.parse(execFileSync('docker', ['inspect', cid]))[0]
if (inspected.Config.Labels['lds.eigenaar'] !== owner || !inspected.HostConfig.ReadonlyRootfs)
  throw Error('Andere werkruimte')
const origin = 'https://studio.test:8443'
const addr = (await lookup('localhost', { family: 4 })).address
const open = new Set()
const server = createServer((socket) => {
  const proc = spawn(
    'docker',
    [
      'exec',
      '-i',
      '-u',
      'studio',
      cid,
      'bash',
      '-ec',
      'exec 3<>/dev/tcp/localhost/8443; cat <&3 & kind=$!; trap "kill $kind 2>/dev/null || true" EXIT; cat >&3',
    ],
    { stdio: ['pipe', 'pipe', 'ignore'] },
  )
  open.add(socket)
  socket.on('error', () => socket.destroy())
  proc.stdin.on('error', () => socket.destroy())
  proc.on('close', () => socket.destroy())
  socket.on('close', () => {
    open.delete(socket)
    proc.stdin.end()
  })
  socket.pipe(proc.stdin)
  proc.stdout.pipe(socket)
})
server.maxConnections = 10
server.listen(0, addr)
await once(server, 'listening')
let browser
try {
  browser = await chromium.launch({
    executablePath: process.env.LDS_CHROMIUM || undefined,
    args: [
      '--disable-background-networking',
      '--disable-sync',
      '--no-proxy-server',
      '--host-resolver-rules=MAP studio.test ' + addr + ':' + server.address().port,
    ],
  })
  let page
  // Na een wijziging in een lokaal testnetwerk kan Chromium ook de
  // volgende navigatie van hetzelfde tabblad onderbreken. Herhaal alleen
  // de leesverzoeken waarmee de eerste aanmeldpagina wordt geladen.
  // Een applicatiefout of een verstuurd formulier wordt nooit herhaald.
  for (let i = 1; i <= 4; i++) {
    page = await browser.newPage({
      ignoreHTTPSErrors: true,
      viewport: { width: 1380, height: 940 },
      locale: 'nl-NL',
    })
    if (process.env.LDS_CI_DIR)
      await page.coverage.startJSCoverage({ resetOnNavigation: false, reportAnonymousScripts: false })
    await page.route('**/*', (r) =>
      new URL(r.request().url()).origin === origin ? r.continue() : r.abort(),
    )
    let netwerkfout = '',
      foutstatus = 0,
      scriptfout = false,
      navigatie = true
    page.on('requestfailed', (r) => {
      if (r.method() !== 'GET' || new URL(r.url()).origin !== origin) return
      const type = r.failure()?.errorText?.match(/net::[A-Z_]+/)?.[0]
      if (type) {
        process.stderr.write('Eerste navigatie ' + i + ' ' + r.resourceType() + ' ' + type + '\n')
        if (type !== 'net::ERR_ABORTED') netwerkfout = type
      }
    })
    page.on('response', (r) => {
      if (r.status() >= 400 && new URL(r.url()).origin === origin) foutstatus = r.status()
    })
    page.on('pageerror', () => {
      scriptfout = true
    })
    try {
      const reply = await page.goto(origin, { waitUntil: 'domcontentloaded', timeout: 8500 })
      if (reply?.status() !== 200) throw Error('Onverwachte HTTP-status')
      navigatie = false
      await page.locator('[name=login]').waitFor({ state: 'visible', timeout: 8500 })
      break
    } catch (error) {
      const type = String(error).match(/net::[A-Z_]+|Timeout/)?.[0]
      process.stderr.write('Eerste navigatie ' + i + ' ' + (type || 'geen antwoord') + '\n')
      process.stderr.write(
        'Eerste navigatie ' + i + ' status ' + foutstatus + ' scriptfout ' + scriptfout + '\n',
      )
      if (
        i === 4 ||
        !type ||
        foutstatus ||
        scriptfout ||
        (!navigatie && netwerkfout !== 'net::ERR_NETWORK_CHANGED')
      )
        throw error
      await page.close()
      await new Promise((resolve) => setTimeout(resolve, i * 350))
    }
  }
  await page.locator('[name=login]').fill(login)
  await page.locator('[name=password]').fill(password)
  const loginButton = page.getByRole('button', { name: 'Aanmelden', exact: true })
  // Een onbereikbare bovenliggende dienst kan HTML teruggeven. De
  // gebruiker moet opnieuw kunnen proberen zonder opnieuw te typen.
  await page.route(
    '**/v1/login',
    (route) =>
      route.fulfill({ status: 502, contentType: 'text/html', body: '<p>Onderhoud in het testlab</p>' }),
    { times: 1 },
  )
  await loginButton.click()
  await expect(page.locator('.error')).toContainText('Studio is tijdelijk onbereikbaar')
  await expect(page.locator('[name=login]')).toHaveValue(login)
  await expect(loginButton).toBeEnabled()
  await loginButton.click()
  await page.getByRole('link', { name: 'Runners', exact: true }).click()
  await page.getByRole('button', { name: 'Nieuwe runner' }).click()
  const form = page.getByRole('dialog')
  await expect(form.getByText(/eenmalige Forgejo-registratie/)).toBeVisible()
  await form.locator('[name=name]').fill('Herstelrunner')
  await form.locator('[name=cpu]').fill('1')
  await form.locator('[name=memory]').fill('1024')
  await form.getByRole('checkbox').check()
  const save = (name) =>
    page.screenshot({
      path: join(process.env.KETEN, 'logs', 'beelden', name + '.png'),
      fullPage: true,
      animations: 'disabled',
    })
  await save('11-forgejo-wizard')
  const pending = page.waitForResponse((r) => r.url().endsWith('/v1/runners/provision'))
  await form.getByRole('button', { name: 'Runner aanmaken' }).click()
  const response = await pending
  if (response.status() !== 202) throw Error('Geen bevestigde reservering')
  const id = (await response.json()).id
  const runner = page.locator('.resource').filter({ hasText: 'Herstelrunner' })
  await expect(runner).toContainText('Registratie opgeruimd', { timeout: 45000 })
  await expect(runner).toContainText('Gesynchroniseerd')
  await expect(runner).toContainText(/Proef #\d+/)
  await expect(runner).toContainText(/Beschikbaar|Bezig/, { timeout: 16000 })
  await save('12-forgejo-resultaat')
  await page.getByRole('link', { name: 'Instellingen', exact: true }).click()
  const capacity = page.locator('.capacityPanel')
  await expect(capacity).toContainText('Extern gezondheidssignaal · Niet gekoppeld')
  await expect(capacity).toContainText('1,5 vCPU')
  await expect(capacity).toContainText('1.024 MiB')
  await expect(capacity).toContainText('Taken toegestaan')
  await page.setViewportSize({ width: 390, height: 844 })
  await capacity.scrollIntoViewIfNeeded()
  if (await page.evaluate(() => document.documentElement.scrollWidth > window.innerWidth))
    throw Error('Beheercontainer valt buiten scherm')
  await capacity.screenshot({ path: join(process.env.KETEN, 'logs', 'beelden', '13-capaciteit.png') })
  await page.setViewportSize({ width: 1380, height: 940 })
  await page.getByRole('button', { name: 'Afmelden' }).click()
  await expect(page.getByRole('heading', { name: 'Welkom terug' })).toBeVisible()
  if (process.env.LDS_CI_DIR) bewaarBereik(await page.coverage.stopJSCoverage(), origin, 'herstel')
  process.stdout.write(JSON.stringify({ id, hersteld: true }))
} finally {
  if (browser) await browser.close()
  for (const s of open) s.destroy()
  server.close()
}
