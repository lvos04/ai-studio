// Geïsoleerde formulierproef met de ongewijzigde browserbestanden van de open webinterface.
import { readFileSync, existsSync, statSync, writeFileSync, mkdirSync } from 'node:fs'
import { join, resolve, sep } from 'node:path'
import { chromium, expect } from '@playwright/test'
import { createHash, randomBytes } from 'node:crypto'
import assert from 'node:assert/strict'
const webapp = process.argv.includes('--webapp')
const nieuw = process.argv.includes('--tweede')
const prefix = nieuw ? 'nieuw-' : ''
const lezer = process.argv.includes('--lezer')
const fouten = []
const root = join(process.env.KETEN, 'tools', 'formulier', 'controle')
const frontend = join(root, 'usr', 'share', 'truenas', 'webui')
const output = join(process.env.KETEN, 'logs', webapp ? 'appformulier' : 'formulier')
mkdirSync(output, { recursive: true })
const origin = 'https://formulier.invalid'
const catalog = readFileSync(join(root, 'apps.json'))
assert.equal(
  createHash('sha256').update(catalog).digest('hex'),
  '8881f03631f2b2f33e61c8c3374b6df07f1ad5357400d83ab4e134c9de9d9ed8',
)
const versions = JSON.parse(readFileSync(join(root, 'catalogus.json')))
const latest = '1.4.11'
const versie = versions[latest]
const details = {
  ...versie.app_metadata,
  name: 'ix-app',
  train: 'stable',
  title: 'Custom App',
  latest_version: latest,
  versions,
  healthy: true,
  installed: false,
}
const naam = 'formulierbeheer'
const demo = randomBytes(24).toString('base64url')
const gebruiker = {
  id: 100,
  uid: 100,
  username: naam,
  account_attributes: ['LOCAL'],
  attributes: {},
  twofactor_auth_configured: false,
  privilege: {
    webui_access: true,
    roles: { $set: lezer ? ['APPS_READ'] : ['APPS_READ', 'APPS_WRITE'] },
    allowlist: [{ method: '*', resource: '*' }],
  },
}
const methods = new Set()
const unknown = new Set()
const rejected = new Set()
let aanvraag
const tijd = () => ({ $date: Date.now() })
function antwoord(method, params) {
  methods.add(method)
  switch (method) {
    case 'auth.login_ex':
      if (params[0]?.username !== naam || params[0]?.password !== demo) return { response_type: 'AUTH_ERR' }
      return { response_type: 'SUCCESS', user_info: gebruiker }
    case 'auth.me':
      return gebruiker
    case 'auth.generate_token':
      return randomBytes(22).toString('hex')
    case 'auth.mechanism_choices':
      return ['PASSWORD_PLAIN']
    case 'auth.twofactor.config':
      return { enabled: false, window: 0 }
    case 'core.set_options':
    case 'user.has_local_administrator_set_up':
    case 'auth.logout':
      return true
    case 'truenas.managed_by_truecommand':
      return false
    case 'system.advanced.login_banner':
      return ''
    case 'core.subscribe':
      return randomBytes(12).toString('hex')
    case 'core.unsubscribe':
      return true
    case 'system.product_type':
      return 'COMMUNITY_EDITION'
    case 'system.ready':
      return true
    case 'system.version':
      return '25.10.8'
    case 'system.info':
      return {
        version: '25.10.8',
        timezone: 'Europe/Amsterdam',
        hostname: 'formulier.invalid',
        datetime: tijd(),
        system_product: 'STUDIO-LAB',
        loadavg: [0, 0, 0],
        uptime_seconds: 40,
        cores: 2,
        physmem: 4 * 1024 ** 3,
        license: null,
      }
    case 'system.general.config':
      return {
        language: 'en',
        timezone: 'Europe/Amsterdam',
        ui_port: 80,
        ui_httpsport: 443,
        ui_httpsredirect: true,
        kbdmap: 'us',
        usage_collection: false,
      }
    case 'system.advanced.config':
      return { login_banner: '', consolemsg: false }
    case 'system.general.timezone_choices':
      return { 'Europe/Amsterdam': 'Europe/Amsterdam', 'Etc/UTC': 'Etc/UTC' }
    case 'system.is_enterprise':
    case 'failover.licensed':
    case 'system.security.info.fips_enabled':
    case 'system.security.info.is_stig_enabled':
      return false
    case 'docker.status':
      return { status: 'RUNNING', description: 'Lokaal formulier' }
    case 'docker.config':
      return { pool: 'proef', dataset: 'proef/apps', enable_image_updates: false }
    case 'catalog.get_app_details':
      assert.equal(params[0], 'ix-app')
      return details
    case 'catalog.config':
      return { preferred_trains: ['stable'], id: 1 }
    case 'app.image.dockerhub_rate_limit':
      return { total_pull_limit: 100, remaining_pull_limit: 99, error: null }
    case 'app.create':
      if (lezer || aanvraag) fouten.push('Onverwachte tweede of onbevoegde aanvraag')
      aanvraag = params[0]
      return
    case 'truenas.is_ix_hardware':
      return false
    case 'auth.set_attribute':
      return true
    case 'system.reboot.info':
      return { boot_id: 'proefstart', reboot_required_reasons: [] }
    case 'tn_connect.config':
      return { enabled: false, status: 'DISABLED' }
    case 'truecommand.config':
      return { enabled: false, status: 'DISABLED' }
    case 'failover.disabled.reasons':
      return []
    case 'service.query':
      return []
    case 'app.latest':
      return [details]
    case 'app.available':
      return [details]
    case 'app.categories':
      return ['ontwikkeling']
    case 'app.query':
    case 'alert.list':
    case 'core.get_jobs':
    case 'app.gpu_choices':
    case 'interface.query':
    case 'pool.query':
      return []
    default:
      unknown.add(method)
      return method?.endsWith('query') ? [] : {}
  }
}
const browser = await chromium.launch({
  slowMo: lezer || webapp ? 0 : 105,
  executablePath: process.env.LDS_CHROMIUM,
  args: ['--disable-background-networking', '--host-resolver-rules=MAP * ~NOTFOUND'],
})
const page = await browser.newPage({
  serviceWorkers: 'block',
  recordVideo:
    lezer || webapp
      ? undefined
      : { dir: join(process.env.KETEN, 'tmp'), size: { width: 1360, height: 940 } },
  viewport: { width: 1360, height: 940 },
  timezoneId: 'Europe/Amsterdam',
  locale: 'en-GB',
})
page.setDefaultTimeout(7500)
page.on('pageerror', () => fouten.push('Fout op pagina'))
page.on('console', (m) => {
  if (m.type() === 'error') fouten.push('Fout in console')
})
await page.routeWebSocket('**/*', (ws) => {
  const url = new URL(ws.url())
  if (url.hostname !== 'formulier.invalid') {
    rejected.add('ws')
    return ws.close()
  }
  ws.onMessage((input) => {
    const { id, method, params = [] } = JSON.parse(String(input))
    const result = antwoord(method, params)
    // De simulatie stopt bij de getoetste aanvraag. Er volgt geen verzonnen installatieresultaat.
    if (method === 'app.create') return
    ws.send(JSON.stringify({ id, jsonrpc: '2.0', result }))
  })
})
await page.route('**/*', (r) => {
  const u = new URL(r.request().url())
  if (u.origin === origin && u.pathname === '/api/boot_id') return r.fulfill({ json: 'proefstart' })
  if (u.origin !== origin || !u.pathname.startsWith('/ui/')) {
    rejected.add(u.pathname)
    return r.abort()
  }
  let file = resolve(frontend, decodeURIComponent(u.pathname.slice(4)))
  if (!file.startsWith(frontend + sep) || !existsSync(file) || !statSync(file).isFile()) {
    if (r.request().isNavigationRequest()) file = join(frontend, 'index.html')
    else {
      rejected.add(u.pathname)
      return r.fulfill({ status: 404 })
    }
  }
  return r.fulfill({ path: file })
})
const shot = async (label) => page.screenshot({ path: join(output, label + '.png') })
const link = origin + '/ui/apps/available/stable/ix-app/install'
try {
  await page.goto(link)
  await page.getByRole('textbox', { name: 'Username' }).fill(naam)
  await page.getByRole('textbox', { name: 'Password' }).fill(demo)
  await page.getByRole('button', { name: 'Log In' }).click()
  await expect(page.getByRole('heading', { name: 'Install Custom App' })).toBeVisible()
  const veld = (naam) => page.getByRole('textbox', { name: naam, exact: true })
  const knop = (naam) => page.getByRole('button', { name: naam, exact: true })
  const groep = (naam) => page.getByRole('group').filter({ hasText: naam })
  const keuze = (naam) => page.getByRole('combobox', { name: naam, exact: true })
  if (lezer) {
    await expect(page.getByText('readonly', { exact: true })).toBeVisible()
    await expect(page.locator('.role-missing').filter({ has: knop('Install') })).toBeVisible()
    await shot('00-alleen-lezen')
    assert.equal(aanvraag, undefined)
    console.log('F89 PASS Het officiële formulier bewaakt het schrijfrecht van de gesimuleerde lezer')
  } else if (webapp) {
    const plan = JSON.parse(
      readFileSync(join(process.env.KETEN, 'logs', 'webimage', prefix + 'wizard.json')),
    )
    assert.equal(plan.schema, 'lds.custom-app/v1')
    assert.equal(plan.published, false)
    const getal = (naam) => page.getByRole('spinbutton', { name: naam, exact: true })
    await veld('Application Name').fill(plan.app_name)
    await veld('Repository').fill(plan.repository)
    await veld('Tag').fill(plan.tag)
    await shot(nieuw ? '205-tweede-tag' : '205-eerste-tag')
    await expect(keuze('Timezone')).toHaveValue("'" + plan.timezone + "' timezone")
    await keuze('Restart Policy').click()
    await page.getByRole('option', { name: /^Unless Stopped/ }).click()
    await page.getByRole('checkbox', { name: 'Custom User' }).check()
    await getal('User ID').fill(String(plan.user))
    await getal('Group ID').fill(String(plan.group))
    await knop('Add Ports').click()
    await getal('Host Port').fill(String(plan.host_port))
    await getal('Container Port').fill(String(plan.container_port))
    await shot(nieuw ? '205-tweede-poort' : '205-eerste-poort')
    await page.getByRole('checkbox', { name: /Enable Resource Limits/i }).check()
    await getal('CPUs').fill(String(plan.cpus))
    await getal('Memory (in MB)').fill(String(plan.memory_mb))
    await getal('Memory (in MB)').blur()
    await shot(nieuw ? '206-tweede-grenzen' : '206-eerste-grenzen')
    await knop('Install').click()
    await expect.poll(() => !!aanvraag).toBeTruthy()
    writeFileSync(join(output, prefix + 'aanvraag.json'), JSON.stringify(aanvraag, null, 2))
  } else {
    await veld('Application Name').fill('leon-studio')
    await veld('Repository').fill('register.invalid:5443/ontwikkeling/leon-studio')
    const tag = '0.1.0@' + process.env.LDS_TEST_DIGEST
    assert.match(tag, /^0\.1\.0@sha256:[a-f0-9]{64}$/)
    await veld('Tag').fill(tag)
    await shot('01-naam')
    const getal = (naam) => page.getByRole('spinbutton', { name: naam, exact: true })
    await expect(keuze('Timezone')).toHaveValue("'Europe/Amsterdam' timezone")
    await knop('Add Environment Variables').click()
    await veld('Name').fill('LDS_ORIGIN')
    await veld('Value').fill('https://studio.invalid:8443')
    await keuze('Restart Policy').click()
    await page.getByRole('option', { name: /^Unless Stopped/ }).click()
    await shot('02-omgeving')
    await knop('Add Ports').click()
    await getal('Host Port').fill('8443')
    await getal('Container Port').fill('8443')
    await groep('Portal Configuration').getByRole('button', { name: 'Add', exact: true }).click()
    await groep('Portal Configuration').getByRole('combobox', { name: 'Protocol' }).click()
    await page.getByRole('option', { name: 'HTTPS', exact: true }).click()
    await page.getByRole('checkbox', { name: /Use Node IP/ }).uncheck()
    await veld('Host').fill('studio.invalid')
    await getal('Port').fill('8443')
    await shot('03-webpoort')
    await knop('Add Storage').click()
    await veld('Mount Path').fill('/data')
    await veld('Dataset Name').fill('studio')
    await page.getByRole('checkbox', { name: 'Enable Resource Limits' }).check()
    await expect(getal('CPUs')).toHaveValue('2')
    await expect(getal('Memory (in MB)')).toHaveValue('4096')
    await shot('04-opslag')
    await knop('Install').click()
    await expect.poll(() => !!aanvraag).toBeTruthy()
    writeFileSync(join(output, 'aanvraag.json'), JSON.stringify(aanvraag, null, 2))
    console.log(
      'F90 PASS Installatieaanvraag uit het officiële formulier lokaal onderschept, zonder externe aanvraag',
    )
  }
  assert.equal(unknown.size, 0, 'Onbekende methode')
  assert.equal(rejected.size, 0, 'Onverwacht netwerkverzoek')
  assert.equal(fouten.length, 0, 'Fout in browser')
  assert.ok(methods.has('catalog.get_app_details'))
  console.log('Gecontroleerde methoden op de simulator', methods.size)
} finally {
  const film = page.video()
  try {
    await page.context().close()
    if (film) {
      await film.saveAs(join(output, 'wizard.webm'))
      await film.delete()
    }
  } finally {
    await browser.close()
  }
}
