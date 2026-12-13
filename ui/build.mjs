import { build } from 'esbuild'
import { execFileSync } from 'node:child_process'
import { cp, mkdir, rm, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { createHash } from 'node:crypto'
// Bouw eerst de webserver en daarna de worker die deze server meelevert.
// Alleen de beheerlaag bevat het workerpakket. Beide blijven buiten de webmap.
for (const [component, executable, source] of [
  ['webimage', 'lds-web', 'webapp'],
  ['workerkit', 'lds-worker', 'worker'],
]) {
  const directory = `internal/${component}/runtime`
  await mkdir(directory, { recursive: true })
  execFileSync(
    'go',
    [
      'build',
      '-trimpath',
      '-buildvcs=false',
      '-mod=readonly',
      '-p',
      '2',
      '-ldflags=-s -w -buildid=',
      '-o',
      `${directory}/${executable}`,
      `./cmd/${source}`,
    ],
    {
      stdio: 'inherit',
      env: { ...process.env, CGO_ENABLED: '0', GOOS: 'linux', GOARCH: 'amd64', GOAMD64: 'v1' },
    },
  )
}
const outdir = 'ui/web/assets'
await rm(outdir, { recursive: true, force: true })
await mkdir(outdir, { recursive: true })
const mapdir = process.env.LDS_CI_DIR && join(process.env.KETEN, 'cache', 'webkaart')
const result = await build({
  write: false,
  sourcemap: 'external',
  sourcesContent: false,
  entryPoints: { app: 'ui/src/app.tsx' },
  outdir,
  bundle: true,
  minify: true,
  splitting: true,
  legalComments: 'eof',
  format: 'esm',
  target: 'es2022',
  assetNames: '[name]-[hash]',
  chunkNames: 'module-[hash]',
  loader: { '.woff2': 'file' },
  define: { 'process.env.NODE_ENV': '"production"' },
})
// Alleen de uitvoer komt in Studio. Er is geen kaart of broncode in de
// webmap en de productiecode bevat geen meetfuncties.
for (const f of result.outputFiles) if (!f.path.endsWith('.map')) await writeFile(f.path, f.contents)
if (mapdir) {
  const app = result.outputFiles.find((f) => f.path.endsWith('/app.js'))
  const sourceMap = result.outputFiles.find((f) => f.path.endsWith('/app.js.map'))
  const hash = createHash('sha256').update(app.contents).digest('hex')
  await mkdir(mapdir, { recursive: true })
  await writeFile(join(mapdir, hash + '.map'), sourceMap.contents)
}
await cp('node_modules/pdfjs-dist/build/pdf.worker.min.mjs', outdir + '/pdf.worker.min.mjs')
console.log('Webinterface gebundeld met lokale lettertypen en PDF-lezer')
