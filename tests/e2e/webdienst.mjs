// Alleen de loopback van de tijdelijke netwerkloze webapp. Geen containerpoort wordt gepubliceerd.
import { chromium, expect } from '@playwright/test'
import { createServer } from 'node:net'
import { once } from 'node:events'
import { lookup } from 'node:dns/promises'
import { execFileSync, spawn } from 'node:child_process'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

const { helper, cid, owner } = JSON.parse(readFileSync(0, 'utf8'))
if (!/^lds-webproef-[a-f0-9]{14}$/.test(owner) || ![helper, cid].every((x) => /^[a-f0-9]{64}$/.test(x)))
  throw Error('Proefidentiteit ontbreekt')
for (const id of [helper, cid]) {
  const cfg = JSON.parse(execFileSync('docker', ['inspect', id]))[0]
  if (
    cfg.Config.Labels['lds.eigenaar'] !== owner ||
    !cfg.HostConfig.ReadonlyRootfs ||
    cfg.HostConfig.NetworkMode !== (id === cid ? 'none' : 'container:' + cid)
  )
    throw Error('Afgeschermd testlab vereist')
}
const out = join(process.env.KETEN, 'logs', 'webimage')
const host = (await lookup('localhost', { family: 4 })).address
const open = new Set()
const server = createServer((socket) => {
  const proc = spawn('docker', ['exec', '-i', helper, 'nc', '-w', '12', 'localhost', '8080'], {
    stdio: ['pipe', 'pipe', 'ignore'],
  })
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
server.maxConnections = 6
server.listen(0, host)
await once(server, 'listening')
const started = Date.now()
let browser
try {
  browser = await chromium.launch({
    executablePath: process.env.LDS_CHROMIUM || undefined,
    args: ['--disable-background-networking', '--disable-sync', '--no-proxy-server'],
  })
  const page = await browser.newPage({ viewport: { width: 1160, height: 760 }, locale: 'nl-NL' })
  const origin = 'http://localhost:' + server.address().port
  const failures = []
  page.on('pageerror', () => failures.push('script'))
  await page.route('**/*', (r) => {
    if (new URL(r.request().url()).origin !== origin) {
      failures.push('extern')
      return r.abort()
    }
    return r.continue()
  })
  const response = await page.goto(origin)
  expect(response.status()).toBe(200)
  expect(response.headers()['content-security-policy']).toContain("script-src 'sha256-")
  await expect(page.getByRole('heading', { name: 'Lokaal scorebord' })).toBeVisible()
  const app = page.locator('output')
  for (const [name, n] of [
    ['Verhoog', 1],
    ['Verhoog', 2],
    ['Verlaag', 1],
    ['Herstel', 0],
  ]) {
    await page.getByRole('button', { name }).click()
    await expect(app).toHaveText(String(n))
  }
  await page.setViewportSize({ width: 390, height: 844 })
  await page.getByRole('button', { name: 'Verhoog' }).click()
  await expect(app).toHaveText('1')
  await page.screenshot({ path: join(out, '62-losse-webapp.png') })
  await page.reload()
  await expect(app).toHaveText('0')
  const reject = await page.request.post(origin + '/')
  expect(reject.status()).toBe(405)
  expect(failures).toEqual([])
  const test = 'Bedien de gedownloade webapp in Docker op desktop en telefoon en weiger een schrijfverzoek'
  writeFileSync(
    join(out, 'container.json'),
    JSON.stringify([{ id: 'F62', test, status: 'PASS', ms: Date.now() - started }], null, 2),
  )
  process.stdout.write('F62 PASS ' + test + '\n')
} finally {
  if (browser) await browser.close()
  for (const s of open) s.destroy()
  server.close()
}
