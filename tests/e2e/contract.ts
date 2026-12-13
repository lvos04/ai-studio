import { beginMeting, meet } from './dekking'
import { session } from './scenario'
// Ontvangen gegevens gaan uitsluitend via een anonieme pijp naar de validator.
// Het rapport bevat alleen namen van routes, regels en aantallen.
import { test as base, type BrowserContext } from '@playwright/test'
import { bewaking } from './bewaking.mjs'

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
      const meting = bewaking(origin, process.env.LDS_MEETNAAM || session, info.testId)
      watch = meting.observe
      observe(context)
      try {
        await use()
      } finally {
        watch = undefined
        await meting.stop()
      }
    },
    { auto: true, timeout: 40000 },
  ],
})
