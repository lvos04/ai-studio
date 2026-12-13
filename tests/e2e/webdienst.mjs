// Alleen de loopback van de tijdelijke netwerkloze webapp. Geen containerpoort wordt gepubliceerd.
import { createHash } from 'node:crypto'
import { chromium, expect } from '@playwright/test'
import { createServer } from 'node:net'
import { once } from 'node:events'
import { lookup } from 'node:dns/promises'
import { execFileSync, spawn } from 'node:child_process'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

const { helper, cid, owner, fase, digest, index } = JSON.parse(readFileSync(0, 'utf8'))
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
  expect(
    createHash('sha256')
      .update(await response.body())
      .digest('hex'),
  ).toBe(index)
  const gezondheidsproef = await page.request.get(origin + '/healthz')
  expect(gezondheidsproef.status()).toBe(200)
  expect(await gezondheidsproef.text()).toBe(digest)
  expect(response.headers()['content-security-policy']).toContain("script-src 'sha256-")
  await expect(page.getByRole('heading', { name: 'Lokaal scorebord' })).toBeVisible()
  if (fase === 'tweede') {
    await expect(page.getByText('Bekijk het programma voor de volgende wedstrijd.')).toBeVisible()
    await expect(page.locator('output')).toHaveCount(0)
    await page.getByRole('button', { name: 'Meer informatie' }).click()
    await expect(page.locator('#info')).toBeVisible()
    await page.getByRole('button', { name: 'Sluiten' }).click()
    await expect(page.locator('#info')).toBeHidden()
    await page.setViewportSize({ width: 390, height: 844 })
    await page.getByRole('button', { name: 'Meer informatie' }).click()
    await expect(page.locator('#info')).toBeVisible()
    await page.screenshot({ path: join(out, '208-webapp-bijgewerkt.png') })
    await page.reload()
    await expect(page.locator('#info')).toBeHidden()
  } else {
    expect(['eerste', 'terug']).toContain(fase)
    await expect(page.getByText('Punten voor de oefenwedstrijd')).toBeVisible()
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
    await page.screenshot({
      path: join(out, fase === 'eerste' ? '62-losse-webapp.png' : '209-webapp-terug.png'),
    })
    await page.reload()
    await expect(app).toHaveText('0')
  }
  const reject = await page.request.post(origin + '/')
  expect(reject.status()).toBe(405)
  expect(failures).toEqual([])
  const [id, test] =
    fase === 'tweede'
      ? ['F208', 'Na de versiewissel de nieuwe informatiepagina in Docker op computer en telefoon bedienen']
      : fase === 'terug'
        ? [
            'F209',
            'Eerste download opnieuw installeren en de oorspronkelijke pagina, status en knoppen opnieuw controleren',
          ]
        : [
            'F62',
            'Bedien de gedownloade webapp in Docker op desktop en telefoon en weiger een schrijfverzoek',
          ]
  writeFileSync(
    join(out, fase === 'eerste' ? 'container.json' : 'container-' + fase + '.json'),
    JSON.stringify([{ id, test, status: 'PASS', ms: Date.now() - started }], null, 2),
  )
  process.stdout.write(id + ' PASS ' + test + '\n')
} finally {
  if (browser) await browser.close()
  for (const s of open) s.destroy()
  server.close()
}
