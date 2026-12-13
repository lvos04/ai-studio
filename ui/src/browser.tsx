import { useEffect, useState } from 'react'
import { Download, Monitor, Smartphone } from 'lucide-react'
import { Modal, Note } from './common'
import { href, sha256, type BrowserScreen, type Goal } from './model'

export function browserMatches(g: Goal) {
  const b = g.browser
  return (
    !!b &&
    b.commit === g.sha &&
    b.digest === g.digest &&
    b.recipe === g.recipe &&
    b.contract_sha256 === g.browser_contract &&
    b.screens.length === 2 &&
    b.screens.every((s) => !s.failed && !s.denied && !s.errors && s.id && s.sha256)
  )
}

function ScreenDialog({ shot, close }: { shot: BrowserScreen; close: () => void }) {
  const [image, setImage] = useState('')
  const [error, setError] = useState(false)
  const [attempt, retry] = useState(0)
  useEffect(() => {
    const controller = new AbortController()
    const reader = new FileReader()
    const failed = () => {
      if (!controller.signal.aborted) setError(true)
    }
    async function read() {
      const response = await fetch(href(shot.id), {
        credentials: 'same-origin',
        cache: 'no-store',
        signal: controller.signal,
      })
      if (!response.ok || response.headers.get('Content-Type') !== 'image/png') return failed()
      const data = await response.arrayBuffer()
      if ((await sha256(data)) !== shot.sha256) return failed()
      if (controller.signal.aborted) return
      reader.onerror = failed
      reader.onload = () => {
        if (!controller.signal.aborted) setImage(String(reader.result))
      }
      reader.readAsDataURL(new Blob([data], { type: 'image/png' }))
    }
    void read().catch(failed)
    return () => {
      controller.abort()
      reader.abort()
    }
  }, [shot.id, shot.sha256, attempt])
  const label = shot.width > 800 ? 'Desktop' : 'Telefoonbreedte'
  return (
    <Modal
      title={'Schermbewijs · ' + label}
      close={close}
      subtitle={shot.width + ' × ' + shot.height + ' pixels'}
    >
      <div className="screenPicture">
        {error ? (
          <>
            <Note kind="warn">De afbeelding ontbreekt of wijkt af van het bewaarde bewijs.</Note>
            <button
              className="ghost"
              onClick={() => {
                setError(false)
                retry(attempt + 1)
              }}
            >
              Afbeelding opnieuw laden
            </button>
          </>
        ) : image ? (
          <>
            <img src={image} alt={'Getoetst scherm op ' + shot.width + ' pixels breed'} />
            <a className="link" href={href(shot.id)} download>
              <Download size={15} /> PNG downloaden
            </a>
          </>
        ) : (
          <p role="status">Afbeelding controleren…</p>
        )}
        <div className="digest">
          <span>SHA-256</span>
          <code>{shot.sha256}</code>
        </div>
      </div>
    </Modal>
  )
}

export function BrowserEvidence({ goal }: { goal: Goal }) {
  const [shot, select] = useState<BrowserScreen>()
  const b = goal.browser
  if (!b) return <div className="imageInfo">Browserproef vereist · nog geen meting vastgelegd</div>
  return (
    <section className="browserProof" aria-label="Browserbewijs">
      <div className="pair">
        <b>Browserproef</b>
        <small>
          Playwright {b.playwright} · Chromium {b.version}
        </small>
      </div>
      {b.screens.map((s, i) => (
        <div key={s.id} className="screenResult">
          <div className="pair">
            <button className="link" onClick={() => select(s)}>
              {i === 0 ? <Monitor size={16} /> : <Smartphone size={16} />}
              {i === 0 ? 'Desktop bekijken' : 'Telefoon bekijken'}
            </button>
            <small>
              {s.width} × {s.height} · {s.checks?.length || 0} controles
            </small>
          </div>
          <p>{s.checks?.join(' · ') || 'Geen stap afgerond'}</p>
          {s.failed && (
            <p className="redText">
              Afwijking bij {s.failed} · {s.errors} fouten · {s.denied} geweigerde verzoeken
            </p>
          )}
        </div>
      ))}
      {shot && <ScreenDialog shot={shot} close={() => select(undefined)} />}
    </section>
  )
}
