import { useEffect, useRef, useState, type FormEvent } from 'react'
import { ChevronRight, Clock3, LockKeyhole, Play, Square, SquareTerminal } from 'lucide-react'
import { volgorde } from './board'
import { Badge, Commit, Empty, Note, Panel } from './common'
import { api, fmt, label, type Goal, type Job, type Project, type Work } from './model'

type Antwoord = { source_job: string; command: string; commit: string; output: string }
type Leessessie = {
  state: 'CLOSED' | 'OPEN' | 'QUEUED' | 'LEASED' | 'RUNNING'
  id?: string
  job?: string
  commit?: string
  worker?: string
  runner?: string
  expires: string
  pending?: string
  answers?: Antwoord[]
}

const opties = [
  ['ls', 'Toon de bronbestanden'],
  ['wc -c index.html', 'Tel de bytes van een bestand'],
  ['sha256sum index.html', 'Controleer de SHA-256 van een bestand'],
  ['git rev-parse HEAD', 'Toon de volledige Git-commit'],
  ['herbouw', 'Maak het webpakket opnieuw in het geheugen en controleer de hash'],
]

function Lezen({ w, p, job }: { w: Work; p: Project; job: Job }) {
  const { runners, nodes } = w.state.studio
  const runner = runners[job.runner!],
    node = nodes[job.worker!]
  const [status, setStatus] = useState<Leessessie>()
  const [fout, setFout] = useState('')
  const [regel, zetRegel] = useState('')
  const [bevestig, zetBevestig] = useState(false)
  const [naam, zetNaam] = useState('')
  const [laden, herlaad] = useState(0)
  const [bezig, zetBezig] = useState(false)
  const veld = useRef<HTMLInputElement>(null)
  const log = useRef<HTMLDivElement>(null)
  const route = 'jobs/' + job.id + '/terminal'
  const open = status && status.state !== 'CLOSED'
  const rij = status?.answers || []
  const vol = rij.length >= 12
  const actief = !!open && status.state !== 'OPEN'
  const kan =
    node?.state === 'READY' &&
    node.version === w.state.worker_kit?.worker_version &&
    node.worker_sha256 === w.state.worker_kit?.worker_sha256 &&
    !!node.worker_sha256 &&
    runner?.state === 'READY' &&
    !runner.ephemeral &&
    runner.node === node.id &&
    w.state.studio.pressure.mode === 'NORMAL'

  useEffect(() => {
    const ctrl = new AbortController()
    let timer = 0
    async function ophalen() {
      try {
        const data = await api<Leessessie>(route, undefined, ctrl.signal)
        if (ctrl.signal.aborted) return
        if (
          data.state !== 'CLOSED' &&
          (data.job !== job.id ||
            data.worker !== job.worker ||
            data.commit !== p.sha ||
            data.runner !== job.runner ||
            !data.id ||
            data.answers?.some((r) => r.commit !== p.sha || r.source_job !== job.id))
        ) {
          throw Error('De leesuitvoer hoort bij een andere taak of bronversie.')
        }
        setStatus(data)
        setFout('')
        if (data.state !== 'CLOSED') {
          timer = window.setTimeout(ophalen, data.state === 'OPEN' ? 6000 : 500)
        }
      } catch (e) {
        if (!ctrl.signal.aborted) {
          setStatus(undefined)
          setFout((e as Error).message)
        }
      }
    }
    void ophalen()
    return () => {
      ctrl.abort()
      window.clearTimeout(timer)
    }
  }, [route, job.id, job.worker, job.runner, p.sha, laden])
  useEffect(() => {
    if (log.current) log.current.scrollTop = log.current.scrollHeight
    if (open && !actief && !vol) veld.current?.focus({ preventScroll: true })
  }, [open, actief, rij.length, vol])

  async function verstuur(actie: 'open' | 'run' | 'close', e?: FormEvent) {
    e?.preventDefault()
    if (bezig) return
    zetBezig(true)
    setFout('')
    try {
      const data = await api<{ id: string; state: Leessessie['state'] }>(route, {
        action: actie,
        commit: p.sha,
        ...(actie === 'open' ? { confirm: naam } : { id: status?.id }),
        ...(actie === 'run' ? { line: regel.trim() } : {}),
      })
      if (actie === 'open') setStatus(undefined)
      if (actie === 'run') setStatus({ ...status!, state: data.state, pending: regel.trim() })
      if (actie === 'close') setStatus(undefined)
      zetRegel('')
      zetNaam('')
      zetBevestig(false)
      herlaad(laden + 1)
    } catch (e) {
      setFout((e as Error).message)
    } finally {
      zetBezig(false)
    }
  }
  return (
    <Panel
      className="readPane"
      title="Leesmodus"
      action={
        open ? (
          <button className="ghost" disabled={bezig} onClick={() => verstuur('close')}>
            <Square size={14} /> Sessie sluiten
          </button>
        ) : (
          <LockKeyhole size={17} aria-label="Afgeschermd" />
        )
      }
    >
      <div className="readBody">
        <div className="meta">
          <Commit sha={p.sha} />
          <span>{node?.name}</span>
          <span>{runner?.name}</span>
        </div>
        {fout && (
          <div role="alert" className="error">
            {fout}{' '}
            {!status && (
              <button className="link" onClick={() => herlaad(laden + 1)}>
                Opnieuw ophalen
              </button>
            )}
          </div>
        )}
        {!status && !fout && <p role="status">Leessessie ophalen…</p>}
        {status && !open && (
          <>
            <p>
              Vraag de verificatieworker naar de bestanden, de commit of de pakketcontrole. De opdrachten
              lezen alleen een kopie in het geheugen van deze worker.
            </p>
            {!kan ? (
              <Note>
                Deze controle vereist dezelfde beschikbare worker, de actuele programmaversie en een
                herbruikbare runner. Controleer ook de capaciteit.
              </Note>
            ) : bevestig ? (
              <form className="readConfirm" onSubmit={(e) => verstuur('open', e)}>
                <label>
                  Typ de projectnaam <strong>{p.name}</strong> ter bevestiging.
                  <input
                    autoComplete="off"
                    autoFocus
                    aria-label="Projectnaam bevestigen"
                    value={naam}
                    onChange={(e) => zetNaam(e.target.value)}
                  />
                </label>
                <p className="fine">
                  Alleen dit tabblad en andere tabbladen met dezelfde aanmelding hebben toegang. Sluit de
                  sessie na gebruik. Ze vervalt na vijf minuten.
                </p>
                <div className="readActions">
                  <button type="submit" className="primary" disabled={naam !== p.name || bezig}>
                    Leesmodus openen
                  </button>
                  <button
                    type="button"
                    className="ghost"
                    onClick={() => {
                      zetNaam('')
                      zetBevestig(false)
                    }}
                  >
                    Annuleren
                  </button>
                </div>
              </form>
            ) : (
              <button className="primary" disabled={bezig} onClick={() => zetBevestig(true)}>
                <SquareTerminal size={16} /> Interactieve modus
              </button>
            )}
          </>
        )}

        {status && open && (
          <>
            <div className="readMeta">
              <span>
                <Clock3 size={14} />
                Tot {fmt(status.expires)}
              </span>
              <span>{rij.length} van 12 opdrachten</span>
            </div>
            <div className="readBox">
              <div ref={log} className="readOut" role="log" tabIndex={0} aria-label="Uitvoer van de worker">
                {!rij.length && <p>Kies een opdracht of typ er een uit de lijst.</p>}
                {rij.map((r, i) => (
                  <div className="readLine" key={i}>
                    <code>› {r.command}</code>
                    <pre>{r.output}</pre>
                  </div>
                ))}
                {actief && (
                  <div className="readLine">
                    <code>› {status.pending}</code>
                    <p>{label(status.state)}</p>
                  </div>
                )}
              </div>
              {vol ? (
                <p role="status">De grens van twaalf opdrachten is bereikt. Sluit deze sessie.</p>
              ) : (
                <form className="readCommand" onSubmit={(e) => verstuur('run', e)}>
                  <ChevronRight size={17} aria-hidden="true" />
                  <input
                    aria-label="Leesopdracht"
                    ref={veld}
                    autoComplete="off"
                    autoCapitalize="none"
                    spellCheck={false}
                    value={regel}
                    placeholder="ls"
                    maxLength={200}
                    disabled={bezig || actief}
                    onChange={(e) => zetRegel(e.target.value)}
                  />
                  <button className="primary" type="submit" disabled={!regel.trim() || bezig || actief}>
                    <Play size={14} /> Uitvoeren
                  </button>
                </form>
              )}
            </div>
            <div className="readExamples">
              {opties.map(([cmd, tekst]) => (
                <button
                  type="button"
                  disabled={bezig || actief || vol}
                  key={cmd}
                  onClick={() => {
                    zetRegel(cmd)
                    veld.current?.focus()
                  }}
                >
                  <code>{cmd}</code>
                  <span>{tekst}</span>
                </button>
              ))}
            </div>
          </>
        )}
      </div>
    </Panel>
  )
}

export function Terminal({ w, p, goal, proof }: { w: Work; p: Project; goal?: Goal; proof?: Goal }) {
  const s = w.state.studio
  const j = proof?.plan && s.jobs[proof.plan[3]]
  const jobs = goal ? volgorde(w, goal) : []
  return (
    <div className="terminalLayout">
      <Panel className="readPane" title="Taaklog" action={goal && <Badge state={goal.state} />}>
        {goal ? (
          <div className="readBody">
            <strong>{goal.prompt}</strong>
            <div className="meta">
              <Commit sha={goal.sha} />
              <span>Meest recente opdracht</span>
            </div>
            <ol className="readJobs" aria-live="polite">
              {jobs.map((t) => (
                <li key={t.id}>
                  <div className="pair">
                    <b>{t.label}</b>
                    <Badge state={t.state} />
                  </div>
                  <p>{t.reason}</p>
                  <small>
                    {fmt(t.updated)} {t.worker && s.nodes[t.worker] ? ' · ' + s.nodes[t.worker].name : ''}
                  </small>
                </li>
              ))}
            </ol>
            {!jobs.length && <p>{goal.reason || 'Er zijn nog geen taken voor deze opdracht.'}</p>}
          </div>
        ) : (
          <Empty icon={SquareTerminal} title="Nog geen taken">
            Het logboek wordt gevuld zodra je een opdracht start.
          </Empty>
        )}
      </Panel>
      {w.owner && j && j.sha === p.sha ? (
        <Lezen key={j.id} w={w} p={p} job={j} />
      ) : (
        <Panel title="Leesmodus" className="readPane">
          <div className="readBody">
            <Note>
              {w.owner
                ? 'Na een onafhankelijke controle kan de verificatieworker vragen over de actuele versie beantwoorden.'
                : 'Als projectlid kun je het taaklog lezen. Alleen een beheerder kan opdrachten aan de worker geven.'}
            </Note>
          </div>
        </Panel>
      )}
    </div>
  )
}
