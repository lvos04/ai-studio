import { build } from 'esbuild'
import { cp, mkdir, rm } from 'node:fs/promises'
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
