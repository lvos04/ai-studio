// Bewaar uitsluitend uitgevoerde posities uit dezelfde, vooraf gebouwde
// browserbundel. Geen invoer, URL's, browserprofielen of scripts van de preview.
import { createHash, randomUUID } from 'node:crypto'
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join, resolve, dirname } from 'node:path'

// Deze teller werkt ook vanuit de browser in het containerlab.
export function bewaarBereik(entries, origin, session) {
  const doel = process.env.LDS_CI_DIR
  if (!doel) return
  if (dirname(resolve(doel)) !== resolve(process.env.KETEN, 'logs', 'ci') || !/^[-a-z0-9]+$/.test(session))
    throw Error('Onverwachte map voor de uitvoeringsmeting')
  const app = readFileSync('ui/web/assets/app.js', 'utf8')
  const sha256 = createHash('sha256').update(app).digest('hex')
  const runs = entries
    .filter((e) => e.url === origin + '/assets/app.js')
    .map((e) => {
      if (e.source !== app) throw Error('Uitgevoerde bundel wijkt af van de lokale bouw')
      return e.functions
        .filter((f) => f.ranges.length)
        .map((f) => f.ranges.map((r) => [r.startOffset, r.endOffset, r.count > 0 ? 1 : 0]))
    })
  if (!runs.length) return
  const dir = join(doel, 'bereik', session)
  mkdirSync(dir, { recursive: true })
  writeFileSync(join(dir, randomUUID() + '.json'), JSON.stringify({ sha256, runs }))
}
