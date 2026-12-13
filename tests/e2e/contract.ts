import { beginMeting, meet } from './dekking'
import { session } from './scenario'
// Ontvangen gegevens gaan uitsluitend via een anonieme pijp naar de validator.
// Het rapport bevat alleen namen van routes, regels en aantallen.
import { test as base, type BrowserContext, type Response } from '@playwright/test'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { writeFileSync, mkdirSync } from 'node:fs'
import { join } from 'node:path'

let watch: ((ctx: BrowserContext) => void) | undefined
export function observe(ctx: BrowserContext) {
  watch?.(ctx)
}

export const test = base.extend<{ meetContract: void }>({
  page: async ({ page }, use) => {
    await beginMeting(page)
    try {
      await use(page)
    } finally {
      await meet(page)
    }
  },
  meetContract: [
    async ({ context }, use, info) => {
      if (process.env.LDS_TEST_SCHEMA !== '1') {
        await use()
        return
      }
      const origin = process.env.LDS_ORIGIN
      if (process.env.LDS_LAB !== '1' || !origin?.startsWith('https://localhost:'))
        throw Error('Het contract wordt alleen in het eigen lab getoetst.')
      const proc = spawn('python3', ['tests/integratie/contract.py'], { stdio: ['pipe', 'pipe', 'ignore'] })
      const done = once(proc, 'close')
      let log = ''
      let broken = false
      proc.stdout.on('data', (b) => {
        log += b.toString()
      })
      proc.stdin.on('error', () => {
        broken = true
      })
      const contexts = new Set<BrowserContext>(),
        pending = new Set<Promise<void>>()
      async function read(response: Response) {
        const url = new URL(response.url())
        if (url.origin !== origin || (!url.pathname.startsWith('/v1/') && url.pathname !== '/healthz'))
          return
        const req = response.request()
        const headers = response.headers()
        const type = headers['content-type']?.split(';')[0]
        const entry: Record<string, unknown> = {
          method: req.method(),
          headers: Object.keys(req.headers()),
          path: url.pathname,
          status: response.status(),
          type,
        }
        if (req.method() === 'POST' && response.ok()) {
          try {
            entry.body = req.postDataJSON()
          } catch {
            broken = true
            return
          }
        }
        if (type === 'application/json' && !headers['content-disposition']) {
          try {
            entry.reply = await response.json()
          } catch {
            // Een browser kan een navigatie of lopende aanvraag onderbreken.
            // De validator telt dergelijke antwoorden apart.
          }
        }
        if (!proc.stdin.destroyed) proc.stdin.write(JSON.stringify(entry) + '\n')
        else broken = true
      }
      function onResponse(response: Response) {
        const task = read(response).catch(() => {
          broken = true
        })
        pending.add(task)
        void task.finally(() => pending.delete(task))
      }
      watch = (ctx) => {
        if (contexts.has(ctx)) return
        contexts.add(ctx)
        ctx.on('response', onResponse)
      }
      observe(context)
      try {
        await use()
      } finally {
        watch = undefined
        for (const ctx of contexts) ctx.off('response', onResponse)
        await Promise.all(pending)
        proc.stdin.end()
        const [code] = await done
        if (broken || !log) throw Error('Geen bruikbaar antwoord van de schemavalidator')
        const result = JSON.parse(log)
        const name = process.env.LDS_MEETNAAM || session
        if (!/^[a-z0-9-]{1,60}$/.test(name)) throw Error('Ongeldige meetnaam')
        const dir = join(process.env.KETEN!, 'logs', 'contract', name)
        mkdirSync(dir, { recursive: true })
        writeFileSync(join(dir, info.testId + '.json'), JSON.stringify(result, null, 2))
        if (code !== 0 || Object.keys(result.afwijkingen).length)
          throw Error('Afwijkingen van OpenAPI ' + JSON.stringify(result.afwijkingen))
        if (!Object.keys(result.routes).length) throw Error('Geen bewerkingen gemeten')
      }
    },
    { auto: true, timeout: 40000 },
  ],
})
