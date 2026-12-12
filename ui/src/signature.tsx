import { useState } from 'react'
import { Download, ShieldCheck } from 'lucide-react'
import { api, href, type Work, type Release } from './model'

export function Signature({ w, r }: { w: Work; r: Release }) {
  const trust = w.state.studio.signing_key
  const [error, setError] = useState(''),
    [busy, setBusy] = useState(false)
  if (!trust) return <p className="fine">Lokale proef zonder ondertekenvereiste.</p>
  async function verify(file?: File) {
    if (!file || busy) return
    setBusy(true)
    setError('')
    try {
      if (file.size > 4096) throw Error('Kies het kleine JSON-bewijs van de ondertekening.')
      let doc
      try {
        doc = JSON.parse(await file.text())
      } catch {
        throw Error('Alleen een handtekeningbestand is toegestaan.')
      }
      if (
        doc?.schema !== 'lds.signature/v1' ||
        doc?.purpose !== 'release' ||
        !/^([a-f0-9]{64})$/.test(doc?.sha256) ||
        !/^[a-zA-Z0-9+/]{86}$/.test(doc?.signature) ||
        doc?.key_id !== trust ||
        Object.keys(doc).length !== 5
      )
        throw Error('Onbekende handtekening of een andere sleutel.')
      await api('releases/' + r.id + '/signature', doc)
      await w.refresh()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Het bestand is geweigerd.')
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="signature">
      {r.signature ? (
        <div className="actions">
          <ShieldCheck size={17} />
          Ondertekening bevestigd{' '}
          <a className="link" href={href(r.signature)}>
            <Download size={15} />
            Handtekening
          </a>
        </div>
      ) : (
        <>
          <p className="fine">
            Plaatsing vereist een handtekening op het gedownloade uitgiftebewijs. Houd je privésleutel
            buiten Studio.
          </p>
          {w.owner && (
            <label>
              Ondertekend bewijs
              <input
                type="file"
                accept=".json,application/json"
                disabled={busy}
                onChange={(e) => {
                  void verify(e.target.files?.[0])
                  e.target.value = ''
                }}
              />
            </label>
          )}
          {error && (
            <div className="error" role="alert">
              {error}
            </div>
          )}
        </>
      )}
      <details>
        <summary>Verificatiegegevens</summary>
        <div className="digest">
          <span>Publieke sleutel · SHA-256</span>
          <code>{trust}</code>
        </div>
        <div className="digest">
          <span>Uitgiftebewijs · SHA-256</span>
          <code>{r.evidence_digest}</code>
        </div>
      </details>
    </div>
  )
}
