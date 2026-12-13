import { test } from './contract'
import { expect, type Page } from '@playwright/test'
import { spawn, spawnSync, execFileSync, type ChildProcess } from 'node:child_process'
import { once } from 'node:events'
import { join } from 'node:path'
import { readFileSync, writeFileSync, mkdirSync, existsSync, createWriteStream, statSync } from 'node:fs'
import { createHash, randomBytes, X509Certificate } from 'node:crypto'
const root = process.env.LDS_TEST_ROOT!,
  keten = process.env.KETEN!,
  url = process.env.LDS_ORIGIN!
const withVM = process.env.LDS_TEST_WERKVM === '1'
const dest = join(keten, 'logs', withVM ? 'werkvm' : 'beelden')
const processes: ChildProcess[] = []
async function shot(page: Page, name: string) {
  await page.evaluate(async () => {
    await document.fonts.ready
    window.scrollTo(0, 0)
  })
  await page.screenshot({
    path: join(dest, name + '.png'),
    fullPage: !name.includes('mobiel') && name != '08-goedkeuring',
    animations: 'disabled',
  })
}
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true }).first()
const nav = (page: Page, name: string) =>
  page.getByRole('navigation').getByRole('link', { name, exact: true }).click()
async function width(page: Page) {
  expect(
    await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth),
  ).toBeLessThanOrEqual(1)
}
test('Lokaal webproject van eerste aanmelding tot proefpakket', async ({ page, context }) => {
  test.skip(!root || !keten || !url?.startsWith('https://localhost:'))
  if (withVM) test.setTimeout(245000)
  let vm: ChildProcess | undefined
  mkdirSync(dest, { recursive: true })
  const failures: string[] = []
  await context.route('**/*', (route) => {
    if (new URL(route.request().url()).origin !== url) {
      failures.push('uitgaand verzoek geweigerd')
      return route.abort()
    }
    return route.continue()
  })
  page.on('pageerror', () => failures.push('fout in webinterface'))
  page.on('response', (resp) => {
    if (resp.status() >= 400 && resp.status() !== 401)
      failures.push('HTTP ' + resp.status() + ' ' + new URL(resp.url()).pathname)
  })
  const pass = randomBytes(32).toString('base64url')
  try {
    await page.goto('/')
    await expect(page.getByRole('heading', { name: 'Richt je studio in' })).toBeVisible()
    await shot(page, '01-aanmelden')
    const original = readFileSync(join(dest, '01-aanmelden.png'))
    expect(original).toMatchSnapshot('aanmelden.png', { maxDiffPixels: 0, threshold: 0 })
    const activate = button(page, 'Studio activeren')
    await activate.evaluate((el) => (el.style.opacity = '0'))
    const changed = await page.screenshot({ fullPage: true, animations: 'disabled' })
    expect(changed.equals(original)).toBeFalsy()
    await activate.evaluate((el) => el.style.removeProperty('opacity'))
    await expect(activate).toBeVisible()
    await page
      .getByLabel('Startcode', { exact: false })
      .first()
      .fill(readFileSync(join(root, 'studio', 'startcode'), 'utf8').trim())
    await page.locator('[name=login]').fill('beheer')
    await page.locator('[name=password]').fill(pass)
    await button(page, 'Studio activeren').click()
    await expect(page.getByRole('heading', { name: 'Overzicht', exact: true })).toBeVisible()
    await shot(page, '02-overzicht')
    await nav(page, 'Runners')
    for (const [role, title] of [
      ['maker', 'Ontwerp 01'],
      ['ci', withVM ? 'Bouw 01 · Linux-VM' : 'Bouw 01'],
      ['audit', 'Controle 01'],
    ]) {
      await button(page, 'Worker koppelen').click()
      const dialog = page.getByRole('dialog')
      await dialog.locator('[name=name]').fill(title)
      await dialog.locator('[name=role]').selectOption(role)
      await dialog.getByRole('button', { name: 'Eenmalige code maken' }).click()
      const code = await dialog.locator('.digest code').innerText()
      const work = join(root, role)
      mkdirSync(work, { mode: 0o700 })
      const link = dialog.getByRole('link', { name: 'Download Linux-worker' })
      const path = await link.getAttribute('href')
      const bundle = page.waitForEvent('download')
      await link.click()
      const zip = await bundle
      expect(zip.suggestedFilename()).toBe('lds-worker-' + role + '-linux-amd64.zip')
      const target = join(work, 'pakket.zip')
      await zip.saveAs(target)
      const rawKit = readFileSync(target)
      expect(rawKit.includes(Buffer.from(code))).toBeFalsy()
      if (role === 'maker') {
        // Chromium stuurt voor een bestandsdownload niet altijd een response-event.
        // Lees dezelfde, nog geldige uitnodiging vóór gebruik ook via de gewone web-API.
        const observed = await page.evaluate(async (href) => {
          if (!href || !href.startsWith('/v1/workers/')) throw Error('Onverwacht downloadadres')
          const response = await fetch(href, { cache: 'no-store', redirect: 'error' })
          const data = await response.arrayBuffer()
          const digest = new Uint8Array(await crypto.subtle.digest('SHA-256', data))
          return {
            status: response.status,
            bytes: data.byteLength,
            hash: Array.from(digest, (x) => x.toString(16).padStart(2, '0')).join(''),
          }
        }, path)
        expect(observed).toEqual({
          status: 200,
          bytes: rawKit.byteLength,
          hash: createHash('sha256').update(rawKit).digest('hex'),
        })
        if (!withVM)
          console.log(
            'F116 PASS Browserdownload en HTTPS-opvraag van dezelfde workeruitnodiging zijn bytegelijk',
          )
      }
      await dialog.getByText('Vingerafdrukken controleren').click()
      await dialog.getByText('Handmatig starten').click()
      const env = { PATH: '/usr/bin:/bin', TMPDIR: work, HOME: work, GOMAXPROCS: '1' }
      const opt = { cwd: work, env }
      expect(execFileSync('unzip', ['-Z1', target], opt).toString().trim().split('\n')).toEqual([
        'lds-worker',
        'koppel.sh',
        'tls.crt',
        'doel',
        'LEESMIJ.txt',
        'SHA256SUMS',
      ])
      execFileSync('unzip', ['-q', target], opt)
      const binary = readFileSync(join(work, 'lds-worker'))
      const leaf = readFileSync(join(work, 'tls.crt'))
      const expected = readFileSync(join(root, 'studio', 'tls.crt'))
      expect(leaf.equals(expected)).toBeTruthy()
      expect(await dialog.getByTestId('worker-hash').innerText()).toBe(
        createHash('sha256').update(binary).digest('hex'),
      )
      expect(await dialog.getByTestId('cert-hash').innerText()).toBe(
        createHash('sha256').update(new X509Certificate(leaf).raw).digest('hex'),
      )
      if (role === 'maker') {
        await dialog.getByText('Handmatig starten').click()
        await dialog.getByText('Vingerafdrukken controleren').click()
        await page.screenshot({
          path: join(dest, '14-werkpakket.png'),
          animations: 'disabled',
          mask: [dialog.locator('.digest code')],
          maskColor: '#354158',
        })
        const bad = spawnSync('bash', ['koppel.sh'], {
          ...opt,
          timeout: 14000,
          input: randomBytes(32).toString('base64url') + '\n',
        })
        expect(bad.status).toBe(1)
        expect(existsSync(join(work, 'identiteit'))).toBeFalsy()
      }
      await dialog.getByRole('button', { name: 'Sluiten', exact: true }).last().click()
      if (withVM && role === 'ci') {
        vm = spawn('python3', [join(process.cwd(), 'tests/integratie/werkvm.py')], {
          cwd: work,
          env: {
            ...env,
            LDS_LAB: '1',
            KETEN: keten,
            LDS_TEST_ROOT: root,
            LDS_ORIGIN: url,
            LDS_VM_DIAGNOSE: process.env.LDS_VM_DIAGNOSE,
          },
          stdio: ['pipe', 'ignore', 'pipe'],
        })
        vm.stderr!.pipe(process.stderr, { end: false })
        processes.push(vm)
        vm.stdin!.end(code + '\n')
        const card = page.locator('.resource').filter({ hasText: title })
        await expect
          .poll(
            async () =>
              vm?.exitCode !== null
                ? 'fout'
                : (await card.textContent())?.includes('Beschikbaar')
                  ? 'verbonden'
                  : 'wacht',
            { timeout: 85000 },
          )
          .not.toBe('wacht')
        expect(vm.exitCode).toBeNull()
        await expect(card).toContainText('Beschikbaar')
        expect(existsSync(join(work, 'identiteit'))).toBeFalsy()
        expect((await page.request.get(path!)).status()).toBe(404)
        await shot(page, '15-werkvm')
        console.log(
          'F109 PASS Gedownloade bouw-worker meldt zich vanuit een schijfloze Linux-VM zonder netwerkkaart',
        )
        continue
      }
      function launch(first: boolean) {
        const proc = spawn('bash', ['koppel.sh'], { ...opt, stdio: ['pipe', 'ignore', 'pipe'] })
        proc.stderr.pipe(createWriteStream(join(work, 'worker.log'), { mode: 0o600, flags: 'a' }))
        processes.push(proc)
        proc.stdin.end(first ? code + '\n' : '')
        return proc
      }
      const proc = launch(true)
      await expect(page.locator('.resource').filter({ hasText: title })).toContainText('Beschikbaar')
      expect(existsSync(join(work, 'koppelcode'))).toBeFalsy()
      expect(statSync(join(work, 'identiteit')).mode & 0o777).toBe(0o600)
      expect((await page.request.get(path!)).status()).toBe(404)
      if (role === 'ci') {
        const before = readFileSync(join(work, 'identiteit'))
        const exit = once(proc, 'exit')
        proc.kill('SIGTERM')
        await exit
        const resumed = launch(false)
        await expect
          .poll(() => readFileSync(join(work, 'worker.log'), 'utf8').split('Worker gekoppeld').length)
          .toBe(3)
        expect(resumed.exitCode).toBeNull()
        expect(before.equals(readFileSync(join(work, 'identiteit')))).toBeTruthy()
      }
      if (role === 'audit' && !withVM) {
        console.log('F105 PASS Drie pakketten gedownload, gecontroleerd en gekoppeld zonder code in de ZIP')
        console.log(
          'F106 PASS Onjuiste code en herhaald downloaden geweigerd, herstart met dezelfde identiteit',
        )
      }
    }
    await nav(page, 'Projecten')
    await button(page, 'Nieuw project').click()
    await page.getByLabel('Projectnaam').fill('Mijn takenlijst')
    await page.getByRole('checkbox').check()
    await button(page, 'Project maken').click()
    await expect(page.getByRole('heading', { name: 'Mijn takenlijst' })).toBeVisible()
    await expect(page.getByText('Gesynchroniseerd', { exact: true })).toBeVisible()
    await button(page, 'Runner maken').click()
    await page.getByRole('checkbox').check()
    await shot(page, '03-runner')
    await button(page, 'Runner aanmaken').click()
    await expect(page.getByRole('dialog')).toHaveCount(0)
    await nav(page, 'Runners')
    await expect(page.locator('.resource').filter({ hasText: 'Linux 1' })).toContainText('Beschikbaar')
    await shot(page, '04-werkers')
    await nav(page, 'Projecten')
    await page
      .getByRole('button', { name: /Mijn takenlijst/ })
      .first()
      .click()
    const assignment = page.getByLabel('Opdracht', { exact: true })
    for (const prefix of ['/doel', '/goal']) {
      await assignment.fill(prefix + '  ')
      await expect(button(page, 'Start opdracht')).toBeDisabled()
      await expect(page.getByText('Schrijf na /doel of /goal wat je wilt maken.')).toBeVisible()
    }
    const task = 'Houd bij wat je deze week wilt doen.'
    await assignment.fill((withVM ? '/doel\n' : '/goal ') + task)
    if (process.env.LDS_PLAN_PATH) {
      const input = page.locator('input[type=file]')
      await input.setInputFiles(process.env.LDS_PLAN_PATH)
      const doc = page.getByLabel('Brondocument')
      await expect(doc).toBeVisible()
      const value = (await doc.inputValue()).replaceAll(/\s/g, '')
      expect(value.includes('Openstaandevalidatiepunten')).toBeTruthy()
      await expect(button(page, 'Eis toevoegen')).toBeDisabled()
      await button(page, 'Plan sluiten').click()
      console.log('Laatste hoofdstuk uit PDF lokaal gelezen en zonder selectie gesloten')
    }
    await page.locator('input[type=file]').setInputFiles({
      name: 'eis.md',
      mimeType: 'text/markdown',
      buffer: Buffer.from('Een taak toevoegen en afronden.'),
    })
    await page.getByLabel('Brondocument').selectText()
    await button(page, 'Eis toevoegen').click()
    await button(page, 'Start opdracht').click()
    await expect(button(page, 'Beoordelen')).toBeVisible({ timeout: 40000 })
    await expect(page.getByRole('heading', { name: task, exact: true })).toBeVisible()
    if (!withVM)
      console.log('F114 PASS Lege opdrachten geblokkeerd en de tekst na /goal als projectopdracht gebruikt')
    await page.locator('details.job summary').nth(3).click()
    await shot(page, '05-werkruimte')
    await button(page, 'Bekijk preview').click()
    const frame = page.frameLocator('iframe')
    await frame.getByLabel('Nieuwe taak').fill('Controleer de release')
    await frame.getByRole('button', { name: 'Voeg toe' }).click()
    await expect(frame.getByText('Controleer de release', { exact: false })).toBeVisible()
    await shot(page, '06-preview')
    await frame.getByRole('button', { name: 'Afronden' }).click()
    await expect(frame.locator('li')).toHaveCount(0)
    await page.setViewportSize({ width: 390, height: 844 })
    await width(page)
    await shot(page, '07-mobiel')
    await button(page, 'Beoordelen').click()
    await page.locator('textarea[name=reason]').fill('Toevoegen en afronden gecontroleerd in de browser.')
    await page.getByRole('checkbox').check()
    await width(page)
    await shot(page, '08-goedkeuring')
    await button(page, 'Proefversie vrijgeven').click()
    await expect(page.getByRole('heading', { name: 'Uitgaven', exact: true })).toBeVisible()
    await expect(page.locator('.release')).toHaveCount(1)
    await expect(page.getByText('Tag en alle drie bestanden teruggelezen')).toBeVisible()
    await width(page)
    await shot(page, '09-uitgave-mobiel')
    const download = page.waitForEvent('download')
    await page.getByRole('link', { name: 'Webpakket' }).click()
    const zip = readFileSync((await (await download).path())!)
    const digest = createHash('sha256').update(zip).digest('hex')
    expect(await page.locator('.digest code').innerText()).toBe(digest)
    const proof = await page.getByRole('link', { name: 'Uitgiftebewijs' }).getAttribute('href')
    const manifest = await (await page.request.get(proof!)).json()
    expect(manifest.digest).toBe(digest)
    expect(manifest.jobs).toHaveLength(5)
    expect(manifest.requirements[0]).toContain('afronden')
    writeFileSync(join(keten, 'logs', 'proefpakket.zip'), zip)
    writeFileSync(join(keten, 'logs', 'proefbewijs.json'), JSON.stringify(manifest, null, 2))
    await page.setViewportSize({ width: 1440, height: 960 })
    if (withVM) {
      const index = execFileSync(
        'python3',
        [
          '-c',
          'import io,sys,zipfile; sys.stdout.buffer.write(zipfile.ZipFile(io.BytesIO(sys.stdin.buffer.read())).read("index.html"))',
        ],
        { input: zip },
      )
      await button(page, 'Open project').click()
      await button(page, 'Terminal').click()
      await expect(page.getByRole('heading', { name: 'Taaklog' })).toBeVisible()
      await expect(page.locator('.readJobs li')).toHaveCount(5)
      await expect(page.locator('.readJobs li b')).toHaveText([
        'Bron en eisen',
        'Taakversie',
        'Webpakket',
        'Tests en herbouw',
        'Regelcontrole',
      ])
      await expect(page.getByLabel('Leesopdracht')).toHaveCount(0)
      await button(page, 'Interactieve modus').click()
      const bevestig = page.getByLabel('Projectnaam bevestigen')
      await bevestig.fill('Ander project')
      await expect(button(page, 'Leesmodus openen')).toBeDisabled()
      await bevestig.fill('Mijn takenlijst')
      await button(page, 'Leesmodus openen').click()
      const veld = page.getByLabel('Leesopdracht', { exact: true })
      const lijnen = page.getByRole('log', { name: 'Uitvoer van de worker' }).locator('.readLine pre')
      const verwacht = [
        ['ls', 'index.html'],
        ['wc -c index.html', String(index.length) + '  index.html'],
        ['sha256sum index.html', createHash('sha256').update(index).digest('hex') + '  index.html'],
        ['git rev-parse HEAD', manifest.commit],
        ['herbouw', digest + '  web.zip'],
      ]
      for (const [i, [cmd, antwoord]] of verwacht.entries()) {
        await page.locator('.readExamples').getByText(cmd, { exact: true }).click()
        await expect(veld).toHaveValue(cmd)
        if (i === 2) await veld.press('Enter')
        else await button(page, 'Uitvoeren').click()
        await expect(lijnen).toHaveCount(i + 1, { timeout: 20000 })
        if (!i) {
          expect((await lijnen.first().innerText()).split('\n')).toEqual(
            expect.arrayContaining(['index.html', 'lds.project.json']),
          )
        } else expect(await lijnen.nth(i).innerText()).toBe(antwoord)
      }
      await expect(page.locator('.readPane').last()).toContainText('Bouw 01 · Linux-VM')
      await width(page)
      await shot(page, '180-lezen-in-vm')
      await page.setViewportSize({ width: 390, height: 844 })
      await width(page)
      await page.getByRole('log', { name: 'Uitvoer van de worker' }).scrollIntoViewIfNeeded()
      await shot(page, '180-terminal-telefoon')
      await button(page, 'Sessie sluiten').click()
      await expect(button(page, 'Interactieve modus')).toBeVisible()
      await expect(lijnen).toHaveCount(0)
      await page.setViewportSize({ width: 1440, height: 960 })
      writeFileSync(
        join(dest, 'leesproef.json'),
        JSON.stringify(
          {
            schema: 'lds.leesproef/v1',
            commit: manifest.commit,
            pakket: digest,
            bytes: index.length,
            index_sha256: createHash('sha256').update(index).digest('hex'),
            opdrachten: verwacht.map((r) => r[0]),
          },
          null,
          2,
        ),
      )
    }
    await nav(page, 'Overzicht')
    await expect(page.locator('.goalRow')).toBeVisible()
    await shot(page, '10-resultaat')
    await button(page, 'Afmelden').click()
    await expect(page.getByRole('heading', { name: 'Welkom terug' })).toBeVisible()
    await page.locator('[name=login]').fill('beheer')
    await page.locator('[name=password]').fill(pass)
    await button(page, 'Aanmelden').click()
    await expect(page.locator('.goalRow')).toBeVisible()
    await button(page, 'Noodstop').click()
    await page.locator('[name=confirm]').fill('Studio')
    await button(page, 'Alles stoppen').click()
    await expect(button(page, 'Hervatten')).toBeVisible()
    await expect
      .poll(() => processes.every((p) => p.exitCode !== null), { timeout: withVM ? 38000 : 18000 })
      .toBeTruthy()
    if (withVM) {
      expect(vm?.exitCode).toBe(0)
      const meting = JSON.parse(readFileSync(join(dest, 'meting.json'), 'utf8'))
      expect(meting.stappen).toContain('BOUW_EN_VERIFICATIE')
      expect(meting.stappen).toContain('VIJF_LEESOPDRACHTEN')
      console.log(
        'F180 PASS Vijf interactieve leesopdrachten van de VM gecontroleerd tegen de echte browserdownload en de Git-commit',
      )
      expect(meting.stappen).toContain('INGETROKKEN')
      expect(meting.worker_sha256).toBe(
        createHash('sha256')
          .update(readFileSync(join(root, 'ci', 'lds-worker')))
          .digest('hex'),
      )
      console.log(
        'F110 PASS Gast bouwt en verifieert het uitgegeven project en sluit na noodstop met ingetrokken identiteit',
      )
    }
    expect(failures).toEqual([])
  } catch (error) {
    if (page.url().includes('#') && !(await page.getByRole('dialog').count())) await shot(page, 'diagnose')
    const diagnostics = await page.locator('.error,.toast,.warning').allTextContents()
    console.log('Diagnose', diagnostics, failures)
    throw error
  } finally {
    await Promise.all(
      processes.map(async (p) => {
        if (p.exitCode === null) {
          const exit = once(p, 'exit')
          p.kill('SIGTERM')
          await exit
        }
      }),
    )
  }
})
