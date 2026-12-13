// Begin alleen na aanmelden en stop vóór het openen van de containerconsole.
import assert from 'node:assert/strict'
import { mkdirSync, writeFileSync, existsSync } from 'node:fs'
import { setTimeout as pauze } from 'node:timers/promises'

export async function begin(q) {
  assert.equal(new URL(q.url()).origin, 'https://nas.invalid:10443')
  assert.equal(await q.locator('input[type=password]:visible,ix-terminal:visible').count(), 0)
  assert((await q.locator('body').innerText()).includes('Discover Apps'))
  const plek = 'privaat/film-' + Date.now()
  mkdirSync(plek, { mode: 0o700 })
  const begin = performance.now()
  const tijd = () => Math.floor(performance.now() - begin)
  const bijschrift = []
  const frames = []
  let stoppen = false
  const markeer = (tekst) => {
    assert(tekst.length > 0 && tekst.length <= 145)
    bijschrift.push({ ms: tijd(), tekst })
  }
  markeer('In de afgeschermde TrueNAS-VM openen we de gewone wizard voor een eigen app.')
  let fout
  const opnemen = (async () => {
    while (!stoppen && tijd() < 245000) {
      const ms = tijd()
      assert(new URL(q.url()).pathname.startsWith('/ui/apps/'))
      assert(!(await q.locator('input[type=password]:visible,ix-terminal:visible').count()))
      const pad = String(frames.length).padStart(6, '0') + '.jpg'
      const mask = [
        q.getByText(/\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b/),
        q.getByText(/^tcp:\/\//),
        q.locator('input[type=password]:visible,.xterm:visible'),
      ]
      await q.screenshot({
        path: plek + '/' + pad,
        type: 'jpeg',
        quality: 90,
        mask,
        maskColor: '#213e45',
        timeout: 4500,
      })
      frames.push({ ms, pad })
      await pauze(Math.max(15, 159 + ms - tijd()))
    }
  })().catch((e) => {
    fout = e
  })
  const sluit = async () => {
    stoppen = true
    await opnemen
    if (fout) throw fout
    const ms = tijd()
    assert(ms < 245000 && frames.length >= 42)
    assert(!existsSync(plek + '/tijdlijn.json'))
    writeFileSync(plek + '/tijdlijn.json', JSON.stringify({ frames, bijschrift, ms }))
    writeFileSync('privaat/filmmap', plek)
    return { ms, aantal: frames.length }
  }
  await pauze(1150)
  return { markeer, sluit, bezig: () => !stoppen }
}
