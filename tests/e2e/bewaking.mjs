// Zend de inhoud alleen naar een lokale validator. Op schijf komt een telling.
/** @typedef {import('@playwright/test').BrowserContext} BrowserContext */
/** @typedef {import('@playwright/test').Response} Response */
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { writeFileSync, mkdirSync } from 'node:fs'
import { join } from 'node:path'

export function bewaking(origin, name, testId) {
  if (!/^https:\/\/localhost:\d+$/.test(origin)) throw Error('Onverwacht testadres')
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
  /** @type {Set<BrowserContext>} */
  const contexts = new Set()
  /** @type {Set<Promise<void>>} */
  const pending = new Set()
  async function read(response) {
    const url = new URL(response.url())
    if (url.origin !== origin || (!url.pathname.startsWith('/v1/') && url.pathname !== '/healthz')) return
    const req = response.request()
    const headers = response.headers()
    const type = headers['content-type']?.split(';')[0]
    /** @type {Record<string, unknown>} */
    const entry = {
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
    if (
      type === 'application/json' &&
      (!headers['content-disposition'] || req.resourceType() === 'fetch')
    ) {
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
  function onResponse(response) {
    const task = read(response).catch(() => {
      broken = true
    })
    pending.add(task)
    void task.finally(() => pending.delete(task))
  }
  function observe(ctx) {
    if (contexts.has(ctx)) return
    contexts.add(ctx)
    ctx.on('response', onResponse)
  }

  return {
    observe,
    async stop() {
      for (const ctx of contexts) ctx.off('response', onResponse)
      await Promise.all(pending)
      proc.stdin.end()
      const [code] = await done
      if (broken || !log) throw Error('Geen bruikbaar antwoord van de schemavalidator')
      const result = JSON.parse(log)
      if (!/^[a-z0-9-]{1,60}$/.test(name)) throw Error('Ongeldige meetnaam')
      const dir = join(process.env.KETEN, 'logs', 'contract', name)
      mkdirSync(dir, { recursive: true })
      writeFileSync(join(dir, testId + '.json'), JSON.stringify(result, null, 2))
      if (code !== 0 || Object.keys(result.afwijkingen).length)
        throw Error('Afwijkingen van OpenAPI ' + JSON.stringify(result.afwijkingen))
      if (!Object.keys(result.routes).length) throw Error('Geen bewerkingen gemeten')
    },
  }
}
