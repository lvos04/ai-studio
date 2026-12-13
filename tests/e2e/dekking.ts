import { bewaarBereik } from './bereik.mjs'
import type { Page, BrowserContext } from '@playwright/test'
import { session, engine } from './scenario'

const actief = new WeakSet<Page>()
const doel = process.env.LDS_CI_DIR

export async function beginMeting(p: Page) {
  if (engine !== 'chromium' || !doel || actief.has(p)) return
  await p.coverage.startJSCoverage({ resetOnNavigation: false, reportAnonymousScripts: false })
  actief.add(p)
}

export async function extraPagina(ctx: BrowserContext) {
  const p = await ctx.newPage()
  await beginMeting(p)
  return p
}

export async function meet(p: Page) {
  if (!actief.has(p) || !doel || p.isClosed()) return
  actief.delete(p)
  const entries = await p.coverage.stopJSCoverage()
  bewaarBereik(entries, process.env.LDS_ORIGIN, session)
}
// Een echte paginavernieuwing kan de oude uitvoeringscontext opruimen
// voordat Chromium de tellers afgeeft. Lees ze vooraf uit.
export async function voorVernieuwing(p: Page) {
  if (actief.has(p) && p.url() !== 'about:blank') {
    await meet(p)
    await beginMeting(p)
  }
}

export async function herlaad(p: Page) {
  await voorVernieuwing(p)
  await p.reload()
}

export async function sluit(target: Page | BrowserContext) {
  const pages = 'pages' in target ? target.pages() : [target]
  for (const p of pages) await meet(p)
  await target.close()
}
