// Eén sessienaam bepaalt de bestemming van XML, screenshots en contractmetingen.
const requested = process.env.LDS_TEST_BROWSER
if (requested && !['chromium', 'firefox', 'webkit'].includes(requested)) throw Error('Onbekende browser')
export const engine = (requested || 'chromium') as 'chromium' | 'firefox' | 'webkit'
function name() {
  if (requested) return engine
  if (process.env.LDS_TEST_RONDLEIDING === '1') return 'rondleiding'
  if (process.env.LDS_TEST_SJABLOON === '1') return 'sjablonen'
  if (process.env.LDS_TEST_BROWSERJOB === '1') return 'browserjob'
  if (process.env.LDS_TEST_TOEGANG === '1') return 'toegang'
  if (process.env.LDS_TEST_WISSEL === '1') return 'workerwissel'
  if (process.env.LDS_TEST_WERKVM === '1') return 'werkvm'
  if (process.env.LDS_TEST_VRAAG === '1') return 'projectvraag'
  if (process.env.LDS_TEST_OFFLINE === '1') return 'ontwerp'
  if (process.env.LDS_TEST_GITSTORING === '1') return 'gitstoring'
  if (process.env.LDS_TEST_INCIDENT === '1') return 'incident'
  if (process.env.LDS_TEST_APP === '1') return 'webimage'
  if (process.env.LDS_TEST_CLI === '1') return 'cli-browser'
  if (process.env.LDS_TEST_IMPORT === '1') return 'import'
  if (process.env.LDS_TEST_SIGN === '1') return 'ondertekening'
  return process.env.LDS_SCENARIO === 'functies' ? 'functies' : 'browser'
}
export const session = name()
