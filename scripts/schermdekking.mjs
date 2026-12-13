// Leg browserbereik naast de bronnen van de daadwerkelijk geladen app.
// Alleen de statische Studio-bundel en anonieme V8-posities zijn invoer.
import { readFileSync, readdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { createHash } from 'node:crypto'
import { SourceMap } from 'node:module'
import { strict as assert } from 'node:assert'

const k = process.env.KETEN
const dir = join(process.env.LDS_CI_DIR, 'bereik')
const app = readFileSync('ui/web/assets/app.js', 'utf8')
const sha256 = createHash('sha256').update(app).digest('hex')
const data = JSON.parse(readFileSync(join(k, 'cache', 'webkaart', sha256 + '.map'), 'utf8'))
const sourcemap = new SourceMap(data)
const files = {}
const functions = new Map()
const total = new Uint8Array(app.length)
const covered = new Uint8Array(app.length)
const starts = [0]
for (let i = 0; i < app.length; i++) if (app[i] === '\n') starts.push(i + 1)

function referentie(line, col) {
  const e = sourcemap.findEntry(line, col)
  const m = e.originalSource?.match(/^\.\.\/\.\.\/src\/([a-z0-9_-]+\.tsx?)$/)
  if (!m) return
  return {
    pad: 'ui/src/' + m[1],
    regel: e.originalLine + 1,
    kolom: e.originalColumn + 1,
    begin: starts[e.generatedLine] + e.generatedColumn,
  }
}

function functie(start, end, hit) {
  if (start === 0 && end === app.length) return
  const prev = functions.get(start)
  if (prev) {
    if (hit) prev.geraakt = true
    return
  }
  const row = starts.findLastIndex((i) => i <= start)
  const ref = referentie(row, start - starts[row])
  if (!ref) return
  functions.set(start, { ...ref, begin: start, einde: end, geraakt: !!hit })
}

const telling = {}
for (const part of readdirSync(dir).sort()) {
  let runs = 0
  for (const file of readdirSync(join(dir, part)).sort()) {
    if (!file.endsWith('.json')) continue
    const meting = JSON.parse(readFileSync(join(dir, part, file), 'utf8'))
    assert.equal(meting.sha256, sha256, 'Een browser gebruikte een andere webversie')
    for (const instance of meting.runs) {
      const parts = []
      for (const fn of instance) {
        functie(...fn[0])
        parts.push(...fn)
      }
      // Een binnenbereik overschrijft de telling van een ruimere functie.
      // De laatste stap verenigt alle afzonderlijke bezoeken en tabbladen.
      parts.sort((a, b) => a[0] - b[0] || b[1] - a[1])
      covered.fill(0)
      for (const [start, end, hit] of parts) {
        assert(start >= 0 && start < end && end <= app.length && (hit === 0 || hit === 1))
        covered.fill(hit, start, end)
      }
      for (let i = 0; i < covered.length; i++) if (covered[i]) total[i] = 1
      runs++
    }
  }
  if (runs) telling[part] = runs
}

for (let l = 0; l < starts.length; l++) {
  const start = starts[l],
    end = starts[l + 1] ?? app.length
  for (let i = start; i < end; i++) {
    const ref = referentie(l, i - start)
    if (!ref || ref.begin !== i) continue
    const f = (files[ref.pad] ??= { regels: new Map(), functies: [] })
    f.regels.set(ref.regel, !!total[i] || f.regels.get(ref.regel) || false)
  }
}
for (const { pad, ...f } of [...functions.values()].sort((a, b) => a.begin - b.begin))
  if (files[pad]) files[pad].functies.push(f)

let regels = 0,
  functies = 0,
  actief = 0,
  uitgevoerd = 0
const bestanden = []
for (const pad of Object.keys(files).sort()) {
  const f = files[pad]
  const openen = Array.from(f.regels)
    .filter(([, hit]) => !hit)
    .map(([row]) => row)
    .sort((a, b) => a - b)
  const ongebruikt = f.functies.filter((fn) => !fn.geraakt)
  bestanden.push({
    pad,
    regels: f.regels.size,
    regels_geraakt: f.regels.size - openen.length,
    functies: f.functies.length,
    functies_geraakt: f.functies.length - ongebruikt.length,
    niet_gecontroleerd: { regels: openen, functies: ongebruikt },
  })
  regels += f.regels.size
  actief += f.regels.size - openen.length
  functies += f.functies.length
  uitgevoerd += f.functies.length - ongebruikt.length
}
assert(
  Object.keys(telling).length && actief > 0 && uitgevoerd > 0 && bestanden.length >= 15,
  'Geen bruikbare browserregistratie',
)
const inhoud = {
  schema: 'lds.schermdekking/v1',
  sha256,
  bezoeken: telling,
  bestanden,
  samenvatting: { regels, regels_geraakt: actief, functies, functies_geraakt: uitgevoerd },
}
writeFileSync(join(k, 'logs', 'schermdekking.json'), JSON.stringify(inhoud, null, 2) + '\n')
const tekst = [
  '# Uitvoeringsmeting van de Studio-interface',
  '',
  'Chromium leverde de gebruikte codebereiken. De meegebouwde bronkaart koppelt die aan de oorspronkelijke TypeScript-bestanden. De SHA-256 van het opgehaalde programma moet gelijk zijn aan die van de gemeten bouw. Alleen de eigen bronbestanden in de hoofdbundel tellen mee. Bibliotheken, gegenereerde voorbeeldapps en de aparte PDF-lezer vallen erbuiten.',
  '',
  'Een regel telt mee als er een bronverwijzing bestaat. Eén uitgevoerde positie maakt die regel geraakt. Een functie telt mee als de browser er een afzonderlijk bereik voor rapporteert. Ook kleine callbacks in lijsten en foutpaden tellen mee. Deze aantallen beschrijven uitgevoerde code. Ze bewijzen niet de juistheid van een functie. De inhoudelijke controles staan in de functiematrix.',
  '',
  'Programma `' + sha256 + '`.',
  '',
  '| Bestand | Regels geraakt | Functies geraakt |',
  '|---|---:|---:|',
  ...bestanden.map(
    (f) =>
      '| `' +
      f.pad +
      '` | ' +
      f.regels_geraakt +
      ' / ' +
      f.regels +
      ' | ' +
      f.functies_geraakt +
      ' / ' +
      f.functies +
      ' |',
  ),
  '| **Totaal** | **' + actief + ' / ' + regels + '** | **' + uitgevoerd + ' / ' + functies + '** |',
  '',
  '## niet_gecontroleerd',
  '',
  'Niet waargenomen bronregels en functies zijn per bestand terug te vinden in `schermdekking.json`. Een positie kan afhankelijk zijn van specifieke invoer of van browsergedrag. De meting omvat alleen de geregistreerde Chromium-sessies in deze meetreeks.',
  '',
  '',
]
writeFileSync(join(k, 'logs', 'SCHERMDEKKING.md'), tekst.join('\n'))
console.log(
  'Chromium registreerde ' +
    uitgevoerd +
    ' van ' +
    functies +
    ' functies en ' +
    actief +
    ' van ' +
    regels +
    ' gekoppelde regels in ' +
    bestanden.length +
    ' bestanden',
)
