// Gerichte handelingen in de afgeschermde browser. Geen externe verbindingen.
export async function doe(b, stap) {
  const {
    pagina: p,
    actief: q,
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
    lees,
  } = b
  const film = async (tekst, wacht = 1650) => {
    if (ervaring.film?.bezig()) {
      ervaring.film.markeer(tekst)
      await pauze(wacht)
    }
  }
  const tekst = (r, t) => r.getByText(t, { exact: true })
  const knop = (t, r = q) => r.getByRole('button', { name: t, exact: true })
  const veld = (t, r = q) => r.getByRole('textbox', { name: t, exact: true })
  const actief = async (r = q) =>
    [
      new URL(r.url()).pathname,
      (await r.locator('body').innerText()).trim().replace(/[\n \t]+/g, ' '),
    ].join(' • ')
  const nav = async (r, url, ms = 1200) => {
    await r.goto(url, { waitUntil: 'domcontentloaded' })
    await pauze(ms)
  }
  if (stap === 'open') {
    await nav(p, tls + '/ui/', 2000)
    await expect(veld('Username', p).or(p.getByRole('navigation', { name: 'Main menu' }))).toBeVisible({
      timeout: 27000,
    })
    return 'Beheerpagina via HTTPS geopend'
  }
  if (stap === 'aanmelden') {
    if (await p.getByRole('navigation', { name: 'Main menu' }).isVisible())
      return 'Bestaande sessie in beheerpagina'
    const nieuw = await veld('Reenter Password', p).isVisible()
    if (!nieuw) await veld('Username', p).fill('truenas_admin')
    else await expect(veld('Username', p)).toHaveValue('truenas_admin')
    const pw = geheim('beheer')
    await veld('Password', p).fill(pw)
    if (nieuw) await veld('Reenter Password', p).fill(pw)
    await knop(nieuw ? 'Sign In' : 'Log In', p).click()
    await expect(p.getByRole('navigation', { name: 'Main menu' })).toBeVisible({ timeout: 30000 })
    await pauze(1300)
    bewijs(nieuw ? 'eigenaar-ingericht' : 'aanmelding-beheer')
    return 'Sessie van testbeheerder geopend'
  }

  const vanaf = async (pad) => {
    await tab('nas')
    assert([nas, tls].includes(new URL(p.url()).origin))
    if (p.url() !== tls + '/ui/' + pad) await nav(p, tls + '/ui/' + pad, 1800)
    if (await veld('Username', p).isVisible()) {
      await veld('Username', p).fill('truenas_admin')
      await veld('Password', p).fill(geheim('beheer'))
      await knop('Log In', p).click()
      await pauze(2600)
    }
  }
  if (stap === 'certificaat') {
    await vanaf('credentials/certificates')
    if (await tekst(p, 'LDS_Test_CA').isVisible()) {
      bewijs('vertrouwen-aanwezig')
      return 'Eerder geïmporteerd openbaar certificaat gevonden'
    }
    if (!(await p.locator('ix-certificate-add').isVisible()))
      await p.locator('ix-certificate-list button').filter({ hasText: 'Import' }).click()
    const invoer = p.locator('ix-certificate-add')
    await invoer.locator('[formcontrolname="name"] input').fill('LDS_Test_CA')
    await invoer.getByRole('checkbox', { name: 'Add To Trusted Store' }).check()
    const c = lees('privaat/tls/ca.crt', 'utf8')
    assert(!c.includes('PRIVATE'))
    await invoer.locator('[formcontrolname="certificate"] textarea').fill(c)
    await knop('Import', invoer).click()
    await expect(p.getByText('LDS_Test_CA', { exact: true })).toBeVisible({ timeout: 20000 })
    bewijs('vertrouwen-eigen-proefdienst')
    return 'Openbare test-CA toegevoegd binnen de VM'
  }
  if (stap === 'netwerk') {
    await vanaf('system/network')
    if (!(await veld('HTTP Proxy', p).isVisible()))
      await p.locator('ix-network-configuration-card button').filter({ hasText: 'Settings' }).click()
    const host = p.getByRole('combobox', { name: 'Host Name Database' })
    const proxy = veld('HTTP Proxy', p)
    await expect(proxy).toHaveValue('')
    await proxy.fill('http://voorraad.invalid:13128')
    await host.fill(netwerk.kanaal + ' voorraad.invalid register.invalid')
    await host.press('Enter')
    await knop('Save', p).click()
    await pauze(2700)
    await expect(p.locator('ix-network-configuration-card')).toContainText('http://voorraad.invalid:13128')
    bewijs('vaste-proefdiensten')
    return 'Eigen lokale testdiensten geselecteerd via de netwerkinstellingen'
  }
  if (stap === 'opslag') {
    await vanaf('storage')
    await p.locator('a:visible,button:visible').filter({ hasText: 'Create Pool' }).first().click()
    await pauze(1400)
    await expect(p.locator('body')).toContainText('48 GiB × 2', { timeout: 21000 })
    return 'Twee lege gegevensschijven van de VM beschikbaar'
  }
  if (stap === 'apps') {
    await vanaf('apps/installed')
    await expect(
      p.locator('ix-app-settings-button button').filter({ hasText: 'Configuration' }),
    ).toBeVisible({ timeout: 40000 })
    return 'Beheer van apps geopend'
  }
  if (stap === 'controleer-pool') {
    await expect(p.locator('body')).toContainText('Apps Service Running', { timeout: 140000 })
    await expect(p.getByRole('link', { name: 'Discover Apps', exact: true })).toBeEnabled({
      timeout: 35000,
    })
    return 'Apps actief op de eigen testpool'
  }
  if (stap === 'uit') {
    await p.locator('button[name="Power"]').click()
    await p.locator('button[name="power-shut-down"]').click()
    await pauze(450)
    await expect(
      p.getByRole('dialog').getByRole('checkbox', { name: 'Confirm', exact: true }),
    ).toBeVisible()
    return 'Verzoek tot afsluiten in beeld'
  }

  if (stap === 'afsluiten') {
    const v = p.getByRole('dialog')
    await v.getByRole('checkbox', { name: 'Confirm', exact: true }).check()
    await knop('Shut Down', v).click()
    await pauze(800)
    return 'Uitschakelen via de webinterface bevestigd'
  }
  if (stap === 'ontdekken') {
    await p.getByRole('link', { name: 'Discover Apps', exact: true }).click()
    await pauze(760)
    await knop('Custom App', p).click()
    await expect(p.getByRole('heading', { name: 'Install Custom App' })).toBeVisible({ timeout: 18000 })
    bewijs('wizard-geopend')
    return 'Custom App geopend vanuit Apps'
  }
  if (/^profiel-(vorige|studio|web1|web2)$/.test(stap)) {
    assert(q === p)
    const naam = stap.slice(8)
    const plan = profiel[naam]
    const app = naam.startsWith('web')
    assert(plan && plan.tag.endsWith('@' + plan.digest))
    assert(plan.repository === 'register.invalid:5443/ontwikkeling/' + plan.app_name)
    await expect(p.getByRole('heading', { name: 'Install Custom App' })).toBeVisible()
    const getal = (t) => p.getByRole('spinbutton', { name: t, exact: true })
    const keuze = (t) => p.getByRole('combobox', { name: t, exact: true })
    const groep = (t) => p.getByRole('group').filter({ hasText: t })
    await film('De versie van het sjabloon is vastgelegd. De naam verwijst naar de eigen proefinstallatie.')
    await veld('Application Name').fill(plan.app_name)
    await veld('Repository').fill(plan.repository)
    await veld('Tag').fill(plan.tag)
    await beeld(p, naam + '-01-image')
    await film(
      'De tag bevat de volledige digest. TrueNAS haalt het gecontroleerde image uit een tijdelijk TLS-register.',
      2800,
    )
    const zone = keuze('Timezone')
    if ((await zone.inputValue()) !== "'Europe/Amsterdam' timezone") {
      await zone.click()
      await zone.fill('Europe/Amsterdam')
      await p
        .getByRole('option', { name: /Europe\/Amsterdam/ })
        .first()
        .click()
    }
    await expect(zone).toHaveValue("'Europe/Amsterdam' timezone")
    if (!app) {
      await knop('Add Environment Variables').click()
      await veld('Name').fill('LDS_ORIGIN')
      await veld('Value').fill(studio)
    }
    await keuze('Restart Policy').click()
    await p.getByRole('option', { name: /^Unless Stopped/ }).click()
    if (app) {
      await p.getByRole('checkbox', { name: 'Custom User' }).check()
      await getal('User ID').fill(String(plan.user))
      await getal('Group ID').fill(String(plan.group))
    }
    await film(
      'De portal krijgt een eigen TLS-naam. De installatie krijgt geen extra apparaten of systeembeheerrechten.',
      2400,
    )
    await knop('Add Ports').click()
    await getal('Host Port').fill(String(app ? plan.host_port : 8443))
    await getal('Container Port').fill(String(app ? plan.container_port : 8443))
    if (!app) {
      await groep('Portal Configuration').getByRole('button', { name: 'Add', exact: true }).click()
      await groep('Portal Configuration').getByRole('combobox', { name: 'Protocol' }).click()
      await p.getByRole('option', { name: 'HTTPS', exact: true }).click()
      await p.getByRole('checkbox', { name: /Use Node IP/ }).uncheck()
      await veld('Host').fill('studio.invalid')
      await getal('Port').fill('8443')
    }
    await beeld(p, naam + '-02-poorten')
    await film('De eigen HTTPS-poort en de knop Web UI wijzen naar dezelfde dienst.', 2200)
    if (!app) {
      await knop('Add Storage').click()
      await veld('Mount Path').fill('/data')
      await veld('Dataset Name').fill('studio')
      await beeld(p, naam + '-03-opslag')
      await film('Een eigen ixVolume bewaart de projecten, Git en instellingen onder /data.', 2400)
    }
    await p.getByRole('checkbox', { name: /Enable Resource Limits/i }).check()
    if (app) {
      await getal('CPUs').fill(String(plan.cpus))
      await getal('Memory (in MB)').fill(String(plan.memory_mb))
      await getal('Memory (in MB)').blur()
    }
    await expect(getal('CPUs')).toHaveValue(String(app ? plan.cpus : 2))
    await expect(getal('Memory (in MB)')).toHaveValue(String(app ? plan.memory_mb : 4096))
    await expect(knop('Install')).toBeEnabled()
    await beeld(p, naam + '-04-grenzen')
    await film('De beheerlaag krijgt twee virtuele CPU’s en 4096 MiB geheugen.', 2400)
    bewijs('wizard-ingevuld', { keuze: naam })
    return 'Naam, register, digest, machtigingen, poorten en procesgrenzen ingevuld'
  }
  if (stap === 'installeren') {
    const tag = await veld('Tag').inputValue()
    const naam = Object.keys(profiel).find((k) => profiel[k].tag === tag)
    assert(naam)
    await expect(veld('Application Name')).toHaveValue(profiel[naam].app_name)
    await expect(veld('Repository')).toHaveValue(profiel[naam].repository)
    const nr = ervaring.bewerking.length
    await knop('Install').click()
    await expect
      .poll(
        () => ervaring.bewerking.slice(nr).some((b) => b.methode === 'app.create' && b.keuze === naam),
        { timeout: 32000 },
      )
      .toBe(true)
    await film('Na Install verwerkt de middleware de aanvraag en start de app.', 1350)
    await pauze(2700)
    return 'Installatie via de gewone wizard aangevraagd'
  }

  if (stap === 'starten') {
    for (let i = 0; i < 120; i++) {
      try {
        const r = await fetch(nas + '/ui/', { signal: AbortSignal.timeout(1500), redirect: 'manual' })
        if (r.ok) {
          await r.arrayBuffer()
          return 'Webserver bij de proef-VM bereikbaar'
        }
      } catch {}
      await pauze(840)
    }
    throw Error('Nog geen webinterface')
  }

  if (stap === 'spiegelen') {
    await expect(p.locator('body')).toContainText('48 GiB × 2')
    await veld('Name').fill('werkplaats')
    await knop('Next').click()
    const combo = (t) => p.getByRole('combobox', { name: t, exact: true })
    await combo('Layout').click()
    await p.getByRole('option', { name: /^Mirror/i }).click()
    await combo('Disk Size').click()
    await p.getByRole('option', { name: /^48 GiB/ }).click()
    await expect(p.getByRole('combobox', { name: 'Width' })).toContainText('2')
    await expect(p.getByRole('combobox', { name: 'Number of VDEVs' })).toContainText('1')
    await knop('Save And Go To Review').click()
    await pauze(770)
    await beeld(p, 'opslag-overzicht')
    await expect(p.locator('body')).toContainText('1 × MIRROR | 2 × 48 GiB')
    await knop('Create Pool').click()
    const d = p.getByRole('dialog', { name: 'Warning' })
    await expect(d).toContainText('The contents of all added disks will be erased.')
    await d.getByRole('checkbox', { name: 'Confirm' }).check()
    await knop('Continue', d).click()
    await pauze(2300)
    bewijs('spiegel-aangevraagd')
    await expect(p.locator('body')).toContainText('werkplaats', { timeout: 15000 })
    await beeld(p, 'opslag-na-aanmaken')
    bewijs('spiegel-beschikbaar')
    return 'Twee eigen schijven in spiegelopstelling gecontroleerd'
  }

  if (stap === 'apppool') {
    await p.locator('ix-app-settings-button button').filter({ hasText: 'Configuration' }).click()
    await p.getByRole('menuitem', { name: 'Choose Pool' }).click()
    await p.getByRole('combobox', { name: 'Pool' }).click()
    await p.getByRole('option', { name: 'werkplaats', exact: true }).click()
    await beeld(p, 'pool-apps')
    await knop('Choose').click()
    await pauze(1700)
    await expect(p.locator('body')).toContainText('Apps Service Running', { timeout: 120000 })
    await beeld(p, 'apps-actief')
    bewijs('app-pool-toegewezen')
    return 'Apps gestart met de pool werkplaats'
  }

  if (stap === 'portal-voorganger') {
    await expect.poll(async () => await actief(p), { timeout: 115000 }).toContain('leon-studio – Running')
    await beeld(p, 'vorige-actief', [p.getByText(/^tcp:\/\//)])
    bewijs('studio-voorganger-draait')
    const werk = ctx.waitForEvent('page', { timeout: 5500 })
    await knop('Web UI', p).click()
    const u = await werk
    await u.waitForLoadState('domcontentloaded')
    assert.equal(new URL(u.url()).origin, studio)
    ervaring.tab.studio = u
    await pauze(380)
    bewijs('studio-portal-naar-eigen-naam')
    await expect(u.locator('[name=code]')).toBeVisible({ timeout: 17000 })
    return 'Studio-portal op de eigen TLS-hostnaam geopend'
  }

  if (stap === 'containerconsole') {
    await p.getByRole('link', { name: 'Shell', exact: true }).click()
    await pauze(1250)
    return 'Containerconsole geopend'
  }

  if (stap === 'vingerafdruk') {
    await expect(p.getByRole('heading', { name: 'Container Shell' })).toBeVisible()
    const invoer = p.getByRole('textbox', { name: 'Terminal input' })
    await invoer.focus()
    await p.keyboard.type('lds-studio vingerafdruk')
    await p.keyboard.press('Enter')
    await pauze(670)
    const u = ervaring.tab.studio
    assert.equal(new URL(u.url()).origin, studio)
    const { X509Certificate, createHash } = await import('node:crypto')
    const { writeFileSync } = await import('node:fs')
    const regel = (await p.locator('.xterm-rows').innerText()).replace(/\r/g, '')
    const hash = regel.match(/SHA-256\s+([0-9a-f]{64})/i)?.[1]?.toLowerCase()
    assert(hash, 'Geen afdruk gelezen')
    const cdp = await ctx.newCDPSession(u)
    await cdp.send('Network.enable')
    await u.reload()
    const lijst = await cdp.send('Network.getCertificate', { origin: studio + '/' })
    await cdp.detach()
    assert(lijst.tableNames.length > 0)
    const c = new X509Certificate(Buffer.from(lijst.tableNames[0], 'base64'))
    assert.equal(c.checkHost('studio.invalid'), 'studio.invalid')
    assert(Date.parse(c.validFrom) < Date.now() && Date.parse(c.validTo) > Date.now())
    assert(hash === createHash('sha256').update(c.raw).digest('hex'), 'Ongelijke certificaten')
    writeFileSync('privaat/vergelijk.priv', hash, { mode: 0o600 })
    bescherm(hash)
    bewijs('certificaat-portal-gelijk')
    await beeld(u, 'eerste-portal')
    return 'Vingerafdruk uit de containerconsole gelijk aan het actieve browsercertificaat, naam en looptijd gecontroleerd'
  }

  if (stap === 'activeren') {
    const u = ervaring.tab.studio
    assert.equal(new URL(u.url()).origin, studio)
    const { existsSync } = await import('node:fs')
    assert(existsSync('privaat/vergelijk.priv'))
    const input = p.getByRole('textbox', { name: 'Terminal input' })
    const typ = async (c) => {
      await input.focus()
      await p.keyboard.type(c)
      await p.keyboard.press('Enter')
      await pauze(500)
    }
    await typ('cat /data/studio/startcode')
    const regels = (await p.locator('.xterm-rows').innerText()).split(/\r?\n/).map((x) => x.trim())
    const code = regels.find((r) => /^[a-zA-Z0-9_-]{43}$/.test(r))
    assert(code, 'Geen eenmalige code gelezen')
    await u.locator('[name=code]').fill(bescherm(code))
    await u.locator('[name=login]').fill('studioeigenaar')
    await u.locator('[name=password]').fill(geheim('eigenaar'))
    await knop('Studio activeren', u).click()
    await expect(u.getByRole('heading', { name: 'Overzicht', exact: true })).toBeVisible({ timeout: 18000 })
    await typ('test ! -e /data/studio/startcode && echo INGETROKKEN')
    assert(
      (await p.locator('.xterm-rows').innerText()).split(/\r?\n/).some((r) => r.trim() === 'INGETROKKEN'),
      'Startbestand na activatie aanwezig',
    )
    await typ('clear')
    await p.getByRole('link', { name: 'Apps', exact: true }).click()
    await tab('studio')
    bewijs('activatie-code-verwijderd')
    await beeld(u, 'eerste-aanmelding')
    return 'Studio aangemeld, overzicht geopend, startbestand na verbruik verdwenen'
  }

  if (stap === 'project') {
    await knop('Nieuw project').first().click()
    await veld('Projectnaam').fill('Uitleen voor de wijk')
    await q.getByRole('checkbox', { name: /Ik bevestig dit projecttype/ }).check()
    await knop('Project maken').click()
    await pauze(1850)
    await expect(
      q.getByText('Exacte Git-referentie en branchbescherming bevestigd', { exact: true }).first(),
    ).toBeVisible()
    await beeld(q, 'project-voorganger')
    await knop('Git').click()
    await expect.poll(() => actief(), { timeout: 18500 }).toContain('Gesynchroniseerd')
    await expect.poll(() => actief(), { timeout: 18500 }).toContain('directe push geblokkeerd')
    const tekst = await actief()
    assert(
      tekst.includes('Privé in Forgejo') &&
        tekst.includes('Gesynchroniseerd') &&
        tekst.includes('directe push geblokkeerd'),
    )
    const begin = tekst.match(/Beginversie ([0-9a-f]{8})/)[1]
    ervaring.begin = begin
    const { writeFileSync } = await import('node:fs')
    writeFileSync('meting/begin.json', JSON.stringify({ begin }))
    await beeld(q, 'git-voorganger')
    bewijs('git-prive-en-beschermd', { begin })
    return 'Project en Git gecontroleerd'
  }

  if (stap === 'koppelen') {
    await q.getByRole('link', { name: 'Runners', exact: true }).click()
    await knop('Worker koppelen').click()
    const { writeFileSync } = await import('node:fs')
    for (const rol of ['ci', 'maker', 'audit']) {
      const dialoog = q.getByRole('dialog', { name: 'Worker koppelen' })
      if (!(await dialoog.isVisible())) await knop('Worker koppelen').click()
      await veld('Naam van de worker', dialoog).fill('Proef ' + rol)
      await dialoog.getByRole('combobox', { name: 'Rol', exact: true }).selectOption(rol)
      await dialoog
        .getByRole('combobox', { name: 'Toegang', exact: true })
        .selectOption({ label: 'Uitleen voor de wijk' })
      await knop('Eenmalige code maken', dialoog).click()
      const venster = q.getByRole('dialog')
      const code = bescherm((await venster.locator('code').first().innerText()).trim())
      assert(/^[a-zA-Z0-9_-]{43}$/.test(code), 'Onverwachte indeling koppelcode')
      writeFileSync('privaat/' + rol + '.priv', code, { mode: 0o600 })
      const wacht = q.waitForEvent('download', { timeout: 20000 })
      await venster.getByRole('link', { name: 'Download Linux-worker' }).click()
      const bestand = await wacht
      await bestand.saveAs('privaat/' + rol + '.zip')
      bewijs('workerpakket-gedownload', { rol })
      await knop('Sluiten', venster).first().click()
    }
    return 'Drie afzonderlijke rollen beperkt tot het voorbeeldproject en gedownload via de portal'
  }

  if (stap === 'runner') {
    await expect(knop('Nieuwe runner')).toBeEnabled({ timeout: 13500 })
    await beeld(q, 'rollen-gekoppeld')
    await knop('Nieuwe runner').click()
    const d = q.getByRole('dialog', { name: 'Nieuwe runner' })
    await veld('Naam', d).fill('Bouw voor de wijk')
    await d.getByRole('checkbox', { name: /Ik geef deze worker toegang/ }).check()
    await beeld(q, 'runner-wizard')
    await knop('Runner aanmaken', d).click()
    await expect(d).toBeHidden({ timeout: 14000 })
    await pauze(1150)
    await beeld(q, 'runner-beschikbaar')
    bewijs('runner-aangemaakt')
    return 'Runner aangemaakt voor de proef'
  }

  if (stap === 'bouwen') {
    await q.getByRole('link', { name: 'Projecten', exact: true }).click()
    await q.locator('.projectLink').filter({ hasText: 'Uitleen voor de wijk' }).click()
    await veld('Opdracht').fill(
      'Maak een takenlijst voor het uitlenen en terugbrengen van gereedschap in de wijk.',
    )
    await knop('Start opdracht').click()
    await pauze(2600)
    return 'Opdracht voor een takenlijst ingediend'
  }

  if (stap === 'vijf-stappen') {
    await expect(knop('Beoordelen')).toBeVisible({ timeout: 60000 })
    await expect
      .poll(() => actief(), { timeout: 60000 })
      .toContain('Menselijke controle van de proefversie nodig')
    const omschrijving = await actief()
    assert(
      omschrijving.includes('5 van 5 stappen') &&
        omschrijving.includes('Menselijke controle van de proefversie nodig'),
    )
    await beeld(q, 'vijf-stappen')
    bewijs('vijf-stappen-wachten-op-review')
    await tab('nas')
    return 'Vijf taken voltooid en de beoordeling wacht op een besluit'
  }

  async function pin(u) {
    const hash = bescherm(lees('privaat/vergelijk.priv', 'utf8').trim())
    const { X509Certificate, createHash } = await import('node:crypto')
    assert.equal(new URL(u.url()).origin, studio)
    const cdp = await ctx.newCDPSession(u)
    await cdp.send('Network.enable')
    await u.reload()
    const lijst = await cdp.send('Network.getCertificate', { origin: studio + '/' })
    await cdp.detach()
    assert(lijst.tableNames.length > 0)
    const c = new X509Certificate(Buffer.from(lijst.tableNames[0], 'base64'))
    assert.equal(c.checkHost('studio.invalid'), 'studio.invalid')
    assert(Date.parse(c.validFrom) < Date.now() && Date.parse(c.validTo) > Date.now())
    assert(hash === createHash('sha256').update(c.raw).digest('hex'), 'Ongelijke certificaten')
    bewijs('zelfde-certificaat')
  }

  if (stap === 'opnieuw') {
    await expect.poll(async () => await actief(p), { timeout: 100000 }).toContain('leon-studio – Running')
    await beeld(p, 'na-herstart-actief', [p.getByText(/^tcp:\/\//)])
    const werk = ctx.waitForEvent('page', { timeout: 14000 })
    await knop('Web UI', p).click()
    const u = await werk
    await u.waitForLoadState('domcontentloaded')
    ervaring.tab.studio = u
    await tab('studio')
    await pin(u)
    await pauze(630)
    assert(!(await u.locator('[name=code]').isVisible()))
    const opnieuw = await u.locator('[name=login]').isVisible()
    if (opnieuw) {
      await u.locator('[name=login]').fill('studioeigenaar')
      await u.locator('[name=password]').fill(geheim('eigenaar'))
      await knop('Aanmelden', u).click()
    }
    await expect(u.getByRole('heading', { name: 'Overzicht', exact: true })).toBeVisible({ timeout: 18000 })
    bewijs('studio-opnieuw-geopend', { aangemeld: opnieuw })
    return 'Zelfde certificaat, bestaand eigenaarsaccount en geen nieuwe activatie'
  }
  if (stap === 'bekijk') {
    await q.getByRole('link', { name: 'Projecten', exact: true }).click()
    await q.locator('.projectLink').filter({ hasText: 'Uitleen voor de wijk' }).click()
    await expect(knop('Beoordelen')).toBeVisible()
    await expect.poll(async () => await actief()).toContain('5 van 5 stappen')
    await beeld(q, 'project-na-herstart')
    await knop('Git').click()
    const begin = JSON.parse(lees('meting/begin.json')).begin
    await expect.poll(async () => await actief()).toContain('Beginversie ' + begin)
    await expect.poll(async () => await actief()).toContain('directe push geblokkeerd')
    await beeld(q, 'git-na-herstart')
    bewijs('git-beginversie-terug', { begin })
    await knop('Werkruimte').click()
    await knop('Bekijk preview').click()
    await expect(q.frameLocator('iframe').locator('main')).toContainText('uitlenen en terugbrengen')
    bewijs('beoordeling-bewaard')
    return 'Git-beginversie, opdracht, open beoordeling en bijbehorende voorbeeldweergave zijn behouden'
  }

  if (stap === 'besturen') {
    const f = q.frameLocator('iframe')
    await f.getByLabel('Nieuwe taak').fill('Boormachine terugbrengen')
    await knop('Voeg toe', f).click()
    await expect(f.locator('li')).toHaveCount(1)
    await expect(f.locator('li')).toContainText('Boormachine terugbrengen')
    await beeld(q, 'taak-in-voorbeeld')
    await knop('Afronden', f).click()
    await expect(f.locator('li')).toHaveCount(0)
    bewijs('takenlijst-gebruikt')
    return 'In de voorbeeldweergave een taak toegevoegd en afgerond'
  }
  if (stap === 'vrijgeven') {
    await knop('Beoordelen').click()
    const d = q.getByRole('dialog')
    await expect(d).toBeVisible()
    await d
      .locator('[name=reason]')
      .fill('Bij de lokale proef verscheen de uitleentaak en verdween deze na afronding.')
    for (const c of await d.getByRole('checkbox').all()) await c.check()
    await beeld(q, 'besluit-proefversie')
    await knop('Proefversie vrijgeven', d).click()
    await expect(q.getByRole('heading', { name: 'Uitgaven', exact: true })).toBeVisible()
    await expect(q.getByText('Tag en alle drie bestanden teruggelezen').first()).toBeVisible({
      timeout: 27000,
    })
    bewijs('proefversie-vrijgegeven')
    return 'Studio heeft het besluit vastgelegd en de tag en drie bestanden in Forgejo gecontroleerd'
  }
  if (/^downloads-(oud|nieuw|terug|hernieuwd|opgestart)$/.test(stap)) {
    const fase = stap.slice(10)
    const { createHash } = await import('node:crypto')
    const { writeFileSync, mkdirSync } = await import('node:fs')
    const hash = (x) => createHash('sha256').update(x).digest('hex')
    const vorige = fase !== 'oud'
    await q.getByRole('link', { name: 'Uitgaven', exact: true }).click()
    await expect(q.locator('.release').filter({ hasText: 'Uitleen voor de wijk' }).first()).toContainText(
      'Tag en alle drie bestanden teruggelezen',
      { timeout: 24000 },
    )
    const dest = 'privaat/proefversie-' + fase
    mkdirSync(dest, { recursive: true })
    const uit = {}
    for (const [label, pad] of Object.entries({
      Webpakket: 'uitleen.zip',
      SBOM: 'software.json',
      Uitgiftebewijs: 'bewijs.json',
    })) {
      const actie = q.waitForEvent('download', { timeout: 22000 })
      await q.getByRole('link', { name: label, exact: true }).first().click()
      const bestand = await actie
      const naam = dest + '/' + pad
      await bestand.saveAs(naam)
      uit[pad] = hash(lees(naam))
      if (vorige)
        assert(
          lees(naam).equals(lees('privaat/proefversie-oud/' + pad)),
          'Verschillende downloads voor ' + label,
        )
    }
    const manifest = JSON.parse(lees(dest + '/bewijs.json'))
    assert(manifest.digest === uit['uitleen.zip'])
    assert.match(manifest.commit, /^[a-f0-9]{40}$/)
    const resultaat = { bestanden: uit, commit: manifest.commit }
    writeFileSync('meting/downloads-' + fase + '.json', JSON.stringify(resultaat, null, 2))
    await beeld(q, 'uitgave-' + fase)
    bewijs('drie-downloads', { fase, vergeleken: vorige, commit: manifest.commit.slice(0, 8) })
    return vorige
      ? 'Drie downloads na de wissel ongewijzigd en aan dezelfde Git-commit gebonden'
      : 'Drie downloads uit Studio en controle van de webapp tegen het uitgiftebewijs'
  }

  if (stap === 'procesrechten') {
    await expect(p.getByRole('heading', { name: 'Container Shell' })).toBeVisible()
    const invoer = p.getByRole('textbox', { name: 'Terminal input' })
    await invoer.focus()
    const cmd =
      "awk 'FNR==1{n=$2}/^Uid:/{u=$2}/^CapBnd:/{b=$2}/^CapEff:/{e=$2}/^NoNewPrivs:/ && n~/^(tini|lds-studio|postgres|forgejo)$/{print n,u,b,e,$2}' /proc/[0-9]*/status | sort -u"
    await p.keyboard.type(cmd)
    await p.keyboard.press('Enter')
    await pauze(770)
    const regels = (await p.locator('.xterm-rows').innerText())
      .split(/\r?\n/)
      .map((x) => x.trim())
      .filter((x) => /^(tini|lds-studio|postgres|forgejo)\s/.test(x))
    const gezien = {}
    for (const regel of regels) {
      const [naam, uid, grens, actief, nnp] = regel.split(/\s+/)
      assert(
        String(uid) === { tini: '0', 'lds-studio': '16321', forgejo: '16322', postgres: '999' }[naam],
        'Afwijkende procesidentiteit',
      )
      assert(
        parseInt(grens, 16) === 235 && parseInt(actief, 16) === (naam === 'tini' ? 235 : 0) && nnp === '1',
        'Afwijkende rechten',
      )
      gezien[naam] = {
        uid: Number(uid),
        grens: parseInt(grens, 16),
        actief: parseInt(actief, 16),
        geen_extra_rechten: true,
      }
    }
    assert(Object.keys(gezien).length === 4, 'Onvolledige controle van de procesrechten')
    bewijs('daadwerkelijke-procesrechten', gezien)
    await p.keyboard.type('clear')
    await p.keyboard.press('Enter')
    return 'Procesgrenzen in de geïnstalleerde container gelezen. Geen effectieve rechten bij de drie diensten en NoNewPrivs bij alle vier processen.'
  }

  if (stap === 'startfilm') {
    assert(q === p)
    assert(!ervaring.film?.bezig())
    const { begin } = await import('./opname.mjs')
    ervaring.film = await begin(p)
    return 'Opname van de ingelogde installatiepagina gestart'
  }
  if (stap === 'sluitfilm') {
    assert(q === p && ervaring.film?.bezig())
    await expect.poll(async () => await actief(p), { timeout: 115000 }).toContain('leon-studio – Running')
    await beeld(p, 'studio-actief', [p.getByText(/^tcp:\/\//)])
    ervaring.film.markeer('De container draait. De portal is beschikbaar via Web UI.')
    await pauze(4200)
    const meting = await ervaring.film.sluit()
    bewijs('wizard-opgenomen', meting)
    return meting
  }

  if (/^web-(eerste|tweede|terug)$/.test(stap)) {
    const fase = stap.slice(4)
    const tweede = fase === 'tweede'
    const k = tweede ? 'web2' : 'web1'
    const gekozen = profiel[k]
    const digest = JSON.parse(lees('voorraad/pakketten.json', 'utf8'))[k]
    const website = await tab('webapp')
    const gezondheid = async () => {
      try {
        const r = await website.request.get(web + '/healthz', { timeout: 2400 })
        return r.status() === 200 && (await r.text()) === digest
      } catch {
        return false
      }
    }
    await expect.poll(gezondheid, { timeout: 85000 }).toBe(true)
    for (const [width, height] of [
      [1366, 865],
      [390, 844],
    ]) {
      await website.setViewportSize({ width, height })
      const r = await website.goto(web + '/')
      assert.equal(r.status(), 200)
      assert(r.headers()['content-security-policy'].includes("script-src 'sha256-"))
      await expect(website.getByRole('heading', { name: 'Lokaal scorebord' })).toBeVisible()
      if (tweede) {
        await expect(website.getByText('Bekijk het programma voor de volgende wedstrijd.')).toBeVisible()
        await expect(website.locator('output')).toHaveCount(0)
        await knop('Meer informatie', website).click()
        await expect(website.locator('#info')).toBeVisible()
        await beeld(website, 'webapp-' + fase + '-' + width)
        await knop('Sluiten', website).click()
        await expect(website.locator('#info')).toBeHidden()
        await knop('Meer informatie', website).click()
        await website.reload()
        await expect(website.locator('#info')).toBeHidden()
      } else {
        await expect(website.getByText('Punten voor de oefenwedstrijd')).toBeVisible()
        const uit = website.locator('output')
        for (const [naam, n] of [
          ['Verhoog', 1],
          ['Verhoog', 2],
          ['Verlaag', 1],
          ['Herstel', 0],
        ]) {
          await knop(naam, website).click()
          await expect(uit).toHaveText(String(n))
        }
        await knop('Verhoog', website).click()
        await beeld(website, 'webapp-' + fase + '-' + width)
        await website.reload()
        await expect(uit).toHaveText('0')
      }
      assert(await website.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1))
    }
    assert.equal((await website.request.post(web + '/')).status(), 405)
    const { appendFileSync } = await import('node:fs')
    appendFileSync(
      'meting/webapp.jsonl',
      JSON.stringify({
        fase,
        commit: gekozen.commit,
        pakket: digest,
        image: gekozen.digest,
        breedtes: [1366, 390],
        post: 405,
      }) + '\n',
    )
    bewijs('webapp-bediening', { fase, oppervlak: tweede ? 'informatie' : 'teller' })
    await tab('nas')
    return (
      'Webapp ' +
      fase +
      ' via de proef-VM bediend op 1366 en 390 pixels. Inhoud van de gezondheidscontrole gelijk aan de verwachte pakketvingerafdruk'
    )
  }

  if (/^wissel-(studio|vorige|web1|web2)$/.test(stap)) {
    assert(q === p)
    const doel = stap.slice(7)
    const plan = profiel[doel]
    const app = doel.startsWith('web')
    const oud =
      profiel[
        doel === 'studio' ? 'vorige' : doel === 'vorige' ? 'studio' : doel === 'web1' ? 'web2' : 'web1'
      ]
    await expect
      .poll(async () => await actief(p), { timeout: 60000 })
      .toContain(plan.app_name + ' – Running')
    const nr = ervaring.bewerking.length
    await knop('Edit', p).click()
    await expect(veld('Repository')).toHaveValue(plan.repository, { timeout: 17000 })
    await expect(veld('Tag')).toHaveValue(oud.tag)
    if (!app) {
      await expect(veld('Mount Path')).toHaveValue('/data')
      await expect(veld('Dataset Name')).toHaveValue('studio')
    }
    await veld('Tag').fill(plan.tag)
    await veld('Tag').blur()
    await beeld(p, 'wissel-' + doel)
    await knop('Update').click()
    await expect
      .poll(
        () => ervaring.bewerking.slice(nr).some((b) => b.methode === 'app.update' && b.keuze === doel),
        { timeout: 18000 },
      )
      .toBe(true)
    await expect(veld('Tag')).toBeHidden({ timeout: 70000 })
    await expect(p.getByRole('dialog')).toBeHidden({ timeout: 70000 })
    bewijs('nieuwe-versie-aangevraagd', { keuze: doel })
    return 'Via Edit is de vastgelegde versie aangevraagd voor ' + doel
  }

  if (/^verifieer-(studio|vorige|web1|web2)$/.test(stap)) {
    assert(q === p)
    const doel = stap.slice(10)
    const plan = profiel[doel]
    await expect
      .poll(async () => await actief(p), { timeout: 100000 })
      .toContain(plan.app_name + ' – Running')
    await beeld(p, 'actief-' + doel, [p.getByText(/^tcp:\/\//)])
    await knop('Edit', p).click()
    await expect(veld('Repository')).toHaveValue(plan.repository, { timeout: 15000 })
    await expect(veld('Tag')).toHaveValue(plan.tag)
    if (!doel.startsWith('web')) {
      await expect(veld('Mount Path')).toHaveValue('/data')
      await expect(veld('Dataset Name')).toHaveValue('studio')
    }
    await beeld(p, 'teruggelezen-' + doel)
    await p.getByRole('link', { name: 'Apps', exact: true }).click()
    await pauze(810)
    bewijs('versie-teruggelezen', { keuze: doel })
    return 'Running en de juiste registerversie na opnieuw openen bevestigd voor ' + doel
  }

  if (/^vergelijk-(nieuw|terug|hernieuwd|opgestart)$/.test(stap)) {
    const fase = stap.slice(10)
    const u = await tab('studio')
    await pin(u)
    await expect(u.getByRole('link', { name: 'Runners', exact: true })).toBeVisible({ timeout: 18000 })
    await u.getByRole('link', { name: 'Runners', exact: true }).click()
    await expect
      .poll(async () => await actief(u), { timeout: 32000 })
      .toContain('Bouw voor de wijk Beschikbaar')
    for (const rol of ['ci', 'maker', 'audit']) {
      await expect
        .poll(async () => await actief(u), { timeout: 32000 })
        .toContain('Proef ' + rol + ' Beschikbaar')
    }
    await beeld(u, 'rollen-' + fase)
    await u.getByRole('link', { name: 'Projecten', exact: true }).click()
    await u.locator('.projectLink').filter({ hasText: 'Uitleen voor de wijk' }).click()
    await knop('Git', u).click()
    const begin = JSON.parse(lees('meting/begin.json')).begin
    const eind = JSON.parse(lees('meting/downloads-oud.json')).commit.slice(0, 8)
    await expect.poll(async () => await actief(u)).toContain('Beginversie ' + begin)
    await expect.poll(async () => await actief(u)).toContain('Beveiligde hoofdbranch main ' + begin)
    await expect.poll(async () => await actief(u)).toContain('Taakversie ' + eind)
    const tak = (await actief(u)).match(/Actieve branch (\S+) ([a-f0-9]{8})/)
    assert(
      tak && tak[1] !== 'main' && tak[2] === eind,
      'De actieve taakbranch wijst niet naar het uitgiftebewijs',
    )
    await expect.poll(async () => await actief(u)).toContain('directe push geblokkeerd')
    await beeld(u, 'git-' + fase)
    bewijs('bewaarproef', { fase, begin, eind })
    return 'Sessie, TLS-certificaat, beveiligde hoofdbranch en afzonderlijke taakversie behouden. De drie gekoppelde workers en bestaande runner zijn beschikbaar'
  }

  if (stap === 'beheer') {
    await tab('nas')
    return 'TrueNAS-webinterface geopend'
  }

  if (stap === 'applijst') {
    await p.getByRole('link', { name: 'Apps', exact: true }).click()
    await pauze(1200)
    return 'Appoverzicht geopend'
  }

  if (stap === 'selecteer-webapp' || stap === 'selecteer-studio') {
    await tab('nas')
    const naam = stap === 'selecteer-webapp' ? profiel.web1.app_name : 'leon-studio'
    const rij = p.getByText(naam, { exact: true }).first()
    await rij.click()
    await expect.poll(async () => await actief(p), { timeout: 100000 }).toContain(naam + ' – Running')
    return 'App uit het overzicht geselecteerd en actief'
  }
  if (stap === 'wis-webapp' || stap === 'wis-studio') {
    assert(p === q)
    const webapp = stap === 'wis-webapp'
    const naam = webapp ? profiel.web1.app_name : 'leon-studio'
    await expect.poll(async () => await actief(p)).toContain(naam + ' – Running')
    await knop('Delete').click()
    const d = p.getByRole('dialog', { name: 'Delete App' })
    await expect(d).toContainText('Delete ' + naam + '?')
    if (!webapp) await d.getByRole('checkbox', { name: 'Remove iXVolumes', exact: true }).check()
    await d.getByRole('checkbox', { name: 'Remove Images', exact: true }).check()
    await beeld(p, stap + '-keuze', [p.getByText(/^tcp:\/\//)])
    await knop('Delete', d).click()
    await expect(d).toBeHidden({ timeout: 64000 })
    await expect(p.getByText(naam, { exact: true })).toHaveCount(0, { timeout: 28000 })
    await pauze(1150)
    await beeld(p, stap + '-lijst', [p.getByText(/^tcp:\/\//)])
    const doel = webapp ? web : studio
    let mislukt = 0
    for (let i = 0; i < 3; i++) {
      try {
        const r = await p.request.get(doel + '/', { timeout: 2250 })
        if (r.status() > 0) throw Error('Dienst antwoordt nog')
      } catch (e) {
        if (
          !/ECONNRESET|ECONNREFUSED|socket hang up|TLS connection|Timeout|Connection closed/i.test(
            e.message,
          )
        )
          throw e
        mislukt++
      }
      await pauze(320)
    }
    assert.equal(mislukt, 3)
    bewijs('app-verwijderd', { app: webapp ? 'webapp' : 'studio', controles: mislukt })
    return 'Na verwijdering ontbreekt de app in het overzicht en antwoordt de voormalige poort driemaal niet'
  }

  if (stap === 'herstart') {
    await expect.poll(async () => await actief(p)).toContain('leon-studio – Running')
    const aantal = ervaring.bewerking.length
    await knop('Restart App', p).click()
    await expect
      .poll(
        () =>
          ervaring.bewerking.slice(aantal).some((x) => x.methode === 'app.redeploy' && x.app === 'studio'),
        { timeout: 16000 },
      )
      .toBe(true)
    await expect(p.getByRole('dialog', { name: 'Restarting App' })).toBeHidden({ timeout: 75000 })
    await expect.poll(async () => await actief(p), { timeout: 80000 }).toContain('leon-studio – Running')
    assert(ervaring.bewerking.some((x) => x.methode === 'app.redeploy' && x.app === 'studio'))
    await beeld(p, 'herstart-in-apps', [p.getByText(/^tcp:\/\//)])
    bewijs('studio-opnieuw-gestart')
    return 'Opnieuw gestart via TrueNAS Apps en weer actief'
  }

  if (stap === 'lege-installatie') {
    await expect.poll(async () => await actief(p), { timeout: 80000 }).toContain('leon-studio – Running')
    const wacht = ctx.waitForEvent('page', { timeout: 15000 })
    await knop('Web UI', p).click()
    const u = await wacht
    await u.waitForLoadState('domcontentloaded')
    assert.equal(new URL(u.url()).origin, studio)
    await expect(u.locator('[name=code]')).toBeVisible({ timeout: 15000 })
    assert(!(await u.getByRole('link', { name: 'Runners', exact: true }).isVisible()))
    const { createHash, X509Certificate } = await import('node:crypto')
    const cdp = await ctx.newCDPSession(u)
    await cdp.send('Network.enable')
    await u.reload()
    const reeks = await cdp.send('Network.getCertificate', { origin: studio + '/' })
    await cdp.detach()
    const c = new X509Certificate(Buffer.from(reeks.tableNames[0], 'base64'))
    assert(c.checkHost('studio.invalid') === 'studio.invalid')
    const oud = bescherm(lees('privaat/vergelijk.priv', 'utf8').trim())
    assert(oud !== createHash('sha256').update(c.raw).digest('hex'))
    await beeld(u, 'opnieuw-leeg')
    bewijs('nieuwe-installatie-leeg')
    await u.close()
    return 'Na verwijdering inclusief volume start Studio met eigen nieuw certificaat en een leeg activeringsscherm'
  }
  throw Error('Onbekende proefhandeling')
}
