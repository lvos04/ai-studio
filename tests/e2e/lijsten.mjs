import { createRequire } from 'node:module'
import { readFileSync } from 'node:fs'
import assert from 'node:assert/strict'
import { join } from 'node:path'
const require = createRequire(join(process.cwd(), 'package.json'))
const { chromium, firefox, webkit } = require('playwright')
const { expect } = require('@playwright/test')
const axe = require.resolve('axe-core/axe.min.js')
const basis = join(process.env.KETEN, 'logs/browserworker')
const sets = JSON.parse(readFileSync('internal/contract/starters.json', 'utf8'))
for (const motor of [chromium, firefox, webkit]) {
  const browser = await motor.launch({
    executablePath: motor === chromium ? process.env.LDS_CHROMIUM : undefined,
  })
  try {
    for (const s of sets) {
      for (const width of motor === chromium ? [1280, 390] : [390]) {
        const p = await browser.newPage({ viewport: { width, height: 900 }, locale: 'nl-NL' })
        p.setDefaultTimeout(5000)
        const fouten = []
        p.on('request', () => fouten.push('Onverwacht netwerkverzoek'))
        p.on('pageerror', (e) => fouten.push(e.message))
        await p.route('**/*', (r) => r.abort())
        const doc = readFileSync(join(basis, s.id + '.html'), 'utf8')
        await p.setContent(doc)
        const b = (n) => p.getByRole('button', { name: n, exact: true })
        const input = (n) => p.getByLabel(n, { exact: false })
        const lijst = p.locator('#regels>li')
        await b('Regel toevoegen').click()
        await expect(lijst).toHaveCount(0)
        const open = p.locator('#velden input')
        const vul = async (naam) => {
          await open.first().fill(naam)
          for (let i = 1; i < s.fields.length; i++) {
            const veld = open.nth(i),
              kind = s.fields[i].kind
            if (kind === 'keuze') await veld.check()
            else
              await veld.fill({ datum: '2027-01-21', tekst: 'Tafel', aantal: '13', bedrag: '20.21' }[kind])
          }
        }
        await vul('   ')
        await b('Regel toevoegen').click()
        await expect(lijst).toHaveCount(0)
        await vul('Groente')
        await b('Regel toevoegen').click()
        await expect(lijst).toHaveCount(1)
        await vul('Tomaat')
        await b('Regel toevoegen').click()
        await expect(lijst).toHaveCount(2)
        if (s.id.startsWith('bijdragen')) await expect(p.locator('#som')).toContainText('40,42')
        if (s.id.startsWith('voorraad')) await expect(p.locator('#som')).toContainText('26')
        if (s.id.startsWith('uitleen')) await expect(p.locator('#som')).toContainText('2 van 2')
        if (motor === chromium) {
          const origineel = await open.first().inputValue()
          assert.equal(origineel, '')
          const titels = {
            'uitleen-v1': ['Op zee', 'Langs de rivier'],
            'voorraad-v1': ['Tafelkleed', 'Stoel'],
            'bijdragen-v1': ['Middagprogramma', 'Avondprogramma'],
          }[s.id] || ['Ochtend', 'Middag']
          for (let index = 0; index < 2; index++) {
            await b('Bewerk').nth(index).click()
            await open.first().fill(titels[index])
            if (s.id === 'uitleen-v1') await open.nth(1).fill(['Noor', 'Sam'][index])
            if (s.id === 'voorraad-v1') await open.nth(2).fill(['Keukenkast', 'Berging'][index])
            if (s.id === 'uitleen-v1' && index === 0) await open.nth(3).uncheck()
            await b('Wijziging opslaan').click()
          }
          await p.evaluate(() => scrollTo(0, 0))
          await p.screenshot({ path: join(basis, '196-' + s.id + '-' + width + '.png'), fullPage: true })
          for (let index = 0; index < 2; index++) {
            await b('Bewerk').nth(index).click()
            await open.first().fill(index ? 'Tomaat' : 'Groente')
            await b('Wijziging opslaan').click()
          }
        }
        await input('Zoek in de lijst').fill('Tom')
        await expect(lijst).toHaveCount(1)
        await b('Bewerk').click()
        await open.first().fill('Genegeerd')
        await b('Wijziging annuleren').click()
        await expect(lijst).toContainText('Tomaat')
        await b('Bewerk').click()
        await open.first().fill('Paprika')
        await b('Wijziging opslaan').click()
        await expect(lijst).toHaveCount(2)
        await expect(lijst.last()).toContainText('Paprika')
        await input('Zoek in de lijst').fill('niets')
        await expect(p.locator('#leeg')).toHaveText('Geen regels gevonden.')
        await input('Zoek in de lijst').fill('Groente')
        await b('Verwijder').click()
        await expect(p.locator('.vraag')).toContainText('Groente')
        await b('Annuleren').click()
        await expect(lijst).toHaveCount(1)
        await p.locator('summary').click()
        await b('Kopie maken').click()
        const tekst = input('Kopie als JSON')
        const data = JSON.parse(await tekst.inputValue())
        assert.equal(data.regels.length, 2)
        await b('Verwijder').click()
        await b('Ja, verwijder').click()
        await expect(lijst).toHaveCount(0)
        await input('Zoek in de lijst').fill('')
        for (const invoer of [
          '{',
          '{}',
          JSON.stringify({ ...data, velden: [] }),
          JSON.stringify({ ...data, regels: [...data.regels, ['fout']] }),
          JSON.stringify({ ...data, regels: Array(200).fill(data.regels[0]) }),
        ]) {
          await tekst.fill(invoer)
          await b('Regels inlezen').click()
          await expect(lijst).toHaveCount(1)
          await expect(p.locator('#uitkomst')).toContainText('Geen regels toegevoegd')
        }
        data.regels[0][0] = '<i>letterlijke naam</i>'
        await tekst.fill(JSON.stringify(data))
        await b('Regels inlezen').click()
        await expect(lijst).toHaveCount(3)
        await expect(lijst.nth(1)).toContainText('<i>letterlijke naam</i>')
        assert.equal(await p.locator('i').count(), 0)
        await expect(tekst).toHaveValue('')
        await input('Zoek in de lijst').fill('Paprika')
        if (motor === chromium) {
          await p.addScriptTag({ path: axe })
          const audit = await p.evaluate(async () => {
            const r = await window.axe.run(document, {
              runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa'] },
            })
            return r.violations.map((v) => [v.id, v.nodes.map((n) => n.target)])
          })
          assert.deepEqual(audit, [])
          await p.locator('summary').click()
          await p.evaluate(() => scrollTo(0, 0))
          await input('Zoek in de lijst').fill('')
          await p.locator('summary').click()
          await tekst.fill(JSON.stringify({ ...data, regels: Array(197).fill(data.regels[1]) }))
          await b('Regels inlezen').click()
          await expect(lijst).toHaveCount(200)
          await vul('Nog een')
          await b('Regel toevoegen').click()
          await expect(lijst).toHaveCount(200)
          await expect(p.locator('#status')).toContainText('al 200 regels')
        }
        assert(await p.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
        assert.deepEqual(fouten, [])
        await p.close()
        console.log(
          motor.name(),
          width,
          s.id,
          'invoeren, filter, totalen, wijzigen, wissen, export en atomair importeren gecontroleerd',
        )
      }
    }
  } finally {
    await browser.close()
  }
}
console.log(
  'F196 PASS Invoer en kopieën van elk sjabloon in Chromium, Firefox en WebKit bedienen. Over de grens van 200 regels niets toevoegen',
)
console.log(
  'F197 PASS Toegankelijkheid van de ingevulde lijst en het kopieerveld controleren op desktop en telefoonbreedte',
)
