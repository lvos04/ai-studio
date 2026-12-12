import { useState, type FormEvent } from 'react'
import { ArrowRight, MonitorPlay, RotateCcw, Trash2, FileCheck2, FlaskConical } from 'lucide-react'
import { api, fmt, href, type Approval, type Work, type Release, type StagePlan } from './model'
import { Modal, Submit, Commit, Note } from './common'

const titles = { install: 'Versie plaatsen', rollback: 'Versie terugzetten', remove: 'Versie weghalen' }
export function StageActions({ w, r }: { w: Work; r: Release }) {
  const s = w.state.studio,
    p = s.projects[r.project]
  const current = (p.staging && s.deployments[p.staging]) || undefined
  const active = current?.release_id === r.id
  const previous = current?.prior_release === r.id
  const pending = Object.values(s.approvals).find(
    (ap) => ap.stage && ap.project === r.project && ['PENDING', 'APPROVED'].includes(ap.status),
  )
  const [show, setShow] = useState(false)
  const ready = ['LOCAL', 'SYNCED'].includes(r.forge_status) && (!s.signing_key || !!r.signature)
  function request(action: StagePlan['action']) {
    void w.act(async () => {
      await api('deployments/request', {
        target: 'staging',
        action,
        current: p.staging || '',
        release_id: r.id,
        digest: r.digest,
      })
      w.go('akkoorden')
    }, 'Voorstel voor de testomgeving aangemaakt')
  }
  const actions = Object.values(s.deployments)
    .filter(
      (d) =>
        d.project === r.project && (d.release_id === r.id || (!d.release_id && d.prior_release === r.id)),
    )
    .sort((a, b) => b.created.localeCompare(a.created))
  return (
    <section className="staging">
      <div className="pair">
        <div className="meta">
          <FlaskConical size={16} /> <span>Testomgeving</span>
          {active ? (
            <b>{s.stopped ? 'Gepauzeerd' : 'Actief'}</b>
          ) : previous ? (
            <span>Vorige versie</span>
          ) : null}
        </div>
        <div className="actions">
          {active && !s.stopped && (
            <button onClick={() => setShow(!show)} aria-expanded={show}>
              <MonitorPlay size={15} />
              {show ? 'Testomgeving sluiten' : 'Testomgeving openen'}
            </button>
          )}
          {w.owner &&
            !s.stopped &&
            (pending ? (
              <button className="link" onClick={() => w.go('akkoorden')}>
                Naar het voorstel <ArrowRight size={14} />
              </button>
            ) : active ? (
              <button className="link dangerText" onClick={() => request('remove')} disabled={w.busy}>
                <Trash2 size={15} />
                Weghalen
              </button>
            ) : (
              ready && (
                <button onClick={() => request(previous ? 'rollback' : 'install')} disabled={w.busy}>
                  {previous ? (
                    <>
                      <RotateCcw size={15} />
                      Terugzetten
                    </>
                  ) : (
                    <>
                      Plaats in testomgeving <ArrowRight size={15} />
                    </>
                  )}
                </button>
              )
            ))}
        </div>
      </div>
      {active && show && !s.stopped && (
        <div className="preview">
          <iframe
            title="Lokale testomgeving"
            key={p.staging}
            sandbox="allow-scripts"
            referrerPolicy="no-referrer"
            src={'/v1/projects/' + p.id + '/staging'}
          />
        </div>
      )}
      {actions.length > 0 && (
        <details>
          <summary>Testgeschiedenis ({actions.length})</summary>
          {actions.map((d) => (
            <div className="pair" key={d.id}>
              <span>
                {titles[d.action]} · {fmt(d.created)}
              </span>
              <a className="link" href={href(d.evidence)}>
                <FileCheck2 size={15} />
                Plaatsingsbewijs
              </a>
            </div>
          ))}
        </details>
      )}
    </section>
  )
}

export function StageDecision({
  w,
  ap,
  close,
  error,
}: {
  w: Work
  ap: Approval
  close: () => void
  error: string
}) {
  const s = w.state.studio,
    stage = ap.stage!,
    p = s.projects[ap.project],
    r = s.releases[stage.release_id]
  const [reject, setReject] = useState(false)
  const before = stage.current && s.deployments[stage.current]?.release_id
  const [name, setName] = useState('')
  const [reason, setReason] = useState('')
  async function submit(e: FormEvent) {
    e.preventDefault()
    const ok = await w.act(
      async () => {
        if (ap.status === 'PENDING')
          await api('approvals/' + ap.id + '/decision', {
            approve: !reject,
            reason,
            arguments_hash: ap.arguments_hash,
          })
        if (!reject)
          await api('deployments', {
            approval_id: ap.id,
            arguments_hash: ap.arguments_hash,
            confirm: name,
            target: 'staging',
          })
        close()
        w.go(reject ? 'akkoorden' : 'uitgaven')
      },
      reject ? 'Plaatsing geweigerd' : 'Testomgeving bijgewerkt',
    )
    if (!ok) await w.refresh()
  }
  return (
    <Modal
      title={reject ? 'Voorstel weigeren' : titles[stage.action]}
      subtitle={p.name + ' · Lokale testomgeving'}
      close={close}
    >
      <form className="stack" onSubmit={submit}>
        <div className="meta">
          <Commit sha={ap.target} />
          <span>Geldig tot {fmt(ap.expires)}</span>
        </div>
        <div className="checkList">
          <div className="pair">
            <span>Nu actief</span>
            <b>{before ? s.releases[before].version : 'Leeg'}</b>
          </div>
          <div className="pair">
            <span>Na uitvoering</span>
            <b>{stage.action === 'remove' ? 'Leeg' : r.version}</b>
          </div>
        </div>
        <div className="digest">
          <span>SHA-256</span>
          <code>{stage.digest}</code>
        </div>
        <Note>
          Alleen de lokale testpagina verandert. De vorige versie blijft beschikbaar. Er is geen
          datamigratie of installatie op een apparaat.
        </Note>
        {ap.status === 'PENDING' && (
          <label>
            Reden
            <textarea
              required
              maxLength={240}
              name="reason"
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              rows={2}
            />
          </label>
        )}
        {!reject && (
          <label>
            Typ {p.name} ter bevestiging
            <input
              autoComplete="off"
              name="confirm"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          </label>
        )}
        {error && (
          <div className="error" role="alert">
            {error}
          </div>
        )}
        <div className="actions end">
          {ap.status === 'PENDING' && (
            <button type="button" onClick={() => setReject(!reject)}>
              {reject ? 'Terug' : 'Weigeren'}
            </button>
          )}
          <Submit
            busy={w.busy}
            disabled={!['APPROVED', 'PENDING'].includes(ap.status) || (!reject && name !== p.name)}
            danger={reject || stage.action === 'remove'}
          >
            {reject ? 'Weigering bevestigen' : titles[stage.action]}
          </Submit>
        </div>
      </form>
    </Modal>
  )
}
