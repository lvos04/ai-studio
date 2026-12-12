import { useState, useEffect, type FormEvent } from 'react'
import { GitBranch, LockKeyhole, Plus, RefreshCw, ShieldCheck } from 'lucide-react'
import { api, byDate, fmt, type Work, type Project, type Ticket } from './model'
import { Panel, Commit, Note, Empty, Badge, Modal, Submit } from './common'

type Overview = {
  project: string
  private: boolean
  main: string
  branch: string
  tip: string
  protected: boolean
  required_approvals: number
  required_checks: string[]
}

export function Repository({ w, p }: { w: Work; p: Project }) {
  const s = w.state.studio
  const [remote, setRemote] = useState<Overview>(),
    [seq, refresh] = useState(0),
    [error, setError] = useState(''),
    [editing, setEditing] = useState(false),
    [saving, setSaving] = useState(false),
    [problem, setProblem] = useState('')
  const tickets = Object.values(s.tickets)
    .filter((i) => i.project === p.id)
    .sort(byDate)
  const current = remote?.tip === p.sha && remote?.project === p.id
  const ready = w.owner && current && !s.stopped && !w.busy && p.git === 'SYNCED'
  useEffect(() => {
    if (!w.state.forgejo || p.git !== 'SYNCED') return
    const stop = new AbortController()
    setError('')
    setRemote(undefined)
    api<Overview>('projects/' + p.id + '/repository', undefined, stop.signal)
      .then((result) => {
        if (!stop.signal.aborted) setRemote(result)
      })
      .catch((e) => {
        if (!stop.signal.aborted) setError(e.message)
      })
    return () => stop.abort()
  }, [p.id, p.sha, p.git, w.state.forgejo, seq])
  async function send(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = Object.fromEntries(new FormData(e.currentTarget))
    setSaving(true)
    setProblem('')
    try {
      await api('issues', { ...data, project: p.id, commit: p.sha })
      setEditing(false)
      await w.refresh()
    } catch (e) {
      setProblem(e instanceof Error ? e.message : 'Melding niet opgeslagen.')
    } finally {
      setSaving(false)
    }
  }
  function update(i: Ticket, action: string) {
    if (window.prompt('Typ de titel “' + i.title + '” om de status in Forgejo te wijzigen.') !== i.title)
      return
    void w.act(async () => {
      await api('issues/' + i.id + '/action', { action, confirm: i.title })
    }, 'Wijziging in de wachtrij')
  }
  return (
    <div className="cols">
      <div className="stack large">
        <Panel
          title="Git-repository"
          action={
            w.state.forgejo ? (
              <button aria-label="Git-status vernieuwen" className="icon" onClick={() => refresh(seq + 1)}>
                <RefreshCw size={17} />
              </button>
            ) : undefined
          }
        >
          <div className="repo">
            {error ? (
              <Note kind="warn">{error}</Note>
            ) : current ? (
              <>
                <div className="pair">
                  <span className="meta">
                    <LockKeyhole size={15} /> Privé in Forgejo
                  </span>
                  <Badge state="SYNCED" />
                </div>
                <div>
                  <p className="meta">
                    <ShieldCheck size={16} /> Beveiligde hoofdbranch
                  </p>
                  <div className="pair">
                    <b>main</b>
                    <Commit sha={remote.main} />
                  </div>
                  <p className="fine">
                    {remote.required_approvals} beoordeling vereist · {remote.required_checks.join(', ')} ·
                    directe push geblokkeerd
                  </p>
                </div>
                <div>
                  <p className="meta">
                    <GitBranch size={16} />
                    Actieve branch
                  </p>
                  <code>{remote.branch}</code>
                  <div className="meta">
                    <Commit sha={remote.tip} />
                  </div>
                </div>
              </>
            ) : (
              <Note>
                {!w.state.forgejo
                  ? 'Deze installatie gebruikt alleen lokale Git.'
                  : p.git === 'SYNCED'
                    ? 'Actuele Git-status controleren…'
                    : 'Wacht op de Git-bevestiging.'}
              </Note>
            )}
            {p.last_push && !p.last_push.startsWith('0001') && (
              <p className="fine">Ondertekend pushbericht · {fmt(p.last_push)}</p>
            )}
            {p.origin_commit && (
              <div>
                <p className="fine">Oorspronkelijke bron · {p.origin_id}</p>
                <Commit sha={p.origin_commit} />
              </div>
            )}
          </div>
        </Panel>
        <Panel title="Bronversies">
          {[...(p.versions ?? [])].reverse().map((v) => (
            <div key={v.commit} className="resource">
              <div className="pair">
                <span>
                  {v.kind === 'begin' ? 'Beginversie' : v.kind === 'taak' ? 'Taakversie' : 'Bewerking'}
                </span>
                <Commit sha={v.commit} />
              </div>
              <p>
                {fmt(v.created)} {v.path ? ' · ' + v.path : ''}
              </p>
            </div>
          ))}
        </Panel>
      </div>
      <Panel
        title="Meldingen"
        action={
          ready ? (
            <button
              onClick={() => {
                setProblem('')
                setEditing(true)
              }}
            >
              <Plus size={16} />
              Nieuwe melding
            </button>
          ) : undefined
        }
      >
        {tickets.length === 0 ? (
          <Empty title="Nog geen meldingen">Leg een fout of wijziging vast bij de actuele commit.</Empty>
        ) : (
          tickets.map((i) => (
            <article key={i.id} className="resource issue">
              <div className="pair">
                <h3>{i.title}</h3>
                {i.sync !== 'SYNCED' ? (
                  <Badge state={i.sync} />
                ) : (
                  <b>
                    #{i.number} · {i.closed ? 'Gesloten' : 'Open'}
                  </b>
                )}
              </div>
              <p>{i.body}</p>
              <div className="pair">
                <Commit sha={i.commit} />
                {ready && i.sync !== 'PENDING' && (
                  <button
                    onClick={() => update(i, i.sync === 'BLOCKED' ? 'retry' : i.closed ? 'open' : 'close')}
                  >
                    {i.sync === 'BLOCKED' ? 'Opnieuw proberen' : i.closed ? 'Heropenen' : 'Melding sluiten'}
                  </button>
                )}
              </div>
            </article>
          ))
        )}
      </Panel>
      {editing && (
        <Modal
          title="Nieuwe melding"
          subtitle={p.name + ' · Privérepository in Forgejo'}
          close={() => setEditing(false)}
        >
          <form className="stack" onSubmit={send}>
            <Commit sha={p.sha} />
            <label>
              Titel
              <input name="title" autoFocus maxLength={100} required />
            </label>
            <label>
              Omschrijving
              <textarea name="body" maxLength={1400} rows={5} required />
            </label>
            <p className="fine">
              De melding komt bij de getoonde commit in de privérepository. Laat inloggegevens en
              vermeldingen weg.
            </p>
            {problem && (
              <div className="error" role="alert">
                {problem}
              </div>
            )}
            <Submit busy={saving} disabled={!ready}>
              Melding aanmaken
            </Submit>
          </form>
        </Modal>
      )}
    </div>
  )
}
