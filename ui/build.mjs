import { build } from 'esbuild'
import { execFileSync } from 'node:child_process'
import { cp, mkdir, rm } from 'node:fs/promises'
// Dit binaire bestand gaat alleen in het beheer- en workerprogramma, nooit in de webmap.
await mkdir('internal/webimage/runtime', { recursive: true })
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
    'internal/webimage/runtime/lds-web',
    './cmd/webapp',
  ],
  {
    stdio: 'inherit',
    env: { ...process.env, CGO_ENABLED: '0', GOOS: 'linux', GOARCH: 'amd64', GOAMD64: 'v1' },
  },
)
const outdir = 'ui/web/assets'
await rm(outdir, { recursive: true, force: true })
await mkdir(outdir, { recursive: true })
await build({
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
await cp('node_modules/pdfjs-dist/build/pdf.worker.min.mjs', outdir + '/pdf.worker.min.mjs')
console.log('Webinterface gebundeld met lokale lettertypen en PDF-lezer')
