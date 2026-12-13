import { useState } from 'react'
import {
  ArrowDown,
  ArrowRight,
  Columns3,
  Download,
  GitBranch,
  ListTree,
  Pause,
  Play,
  Square,
  Timer,
  Workflow,
} from 'lucide-react'
import { Badge, Commit, Empty, Modal, Note, Panel } from './common'
import { api, fmt, href, label, programName, short, type Goal, type Job, type Work } from './model'

const lijsten = ['Te doen', 'Bezig', 'Onderbroken', 'Voltooid']
function kolom(task: Job) {
  if (task.state === 'QUEUED') return 0
  if (['LEASED', 'RUNNING', 'VERIFYING', 'WAITING_CHILD'].includes(task.state)) return 1
  return task.state === 'SUCCEEDED' ? 3 : 2
}

export function volgorde(w: Work, g: Goal) {
  const alle = Object.values(w.state.studio.jobs).filter((j) => j.goal === g.id && j.project === g.project)
  const taken = new Map(alle.map((j) => [j.id, j]))
  const overzicht: Job[] = []
  function plaats(id: string) {
    const j = taken.get(id)
    if (!j) return
    taken.delete(id)
    overzicht.push(j)
    for (const kind of alle) if (kind.parent === id) plaats(kind.id)
  }
  for (const id of [...(g.extra ?? []), ...(g.plan ?? [])]) plaats(id)
  for (const j of taken.values()) plaats(j.id)
  return overzicht
}
export function toestand(w: Work, g: Goal) {
  if (g.state !== 'RUNNING' && g.state !== 'QUEUED') return g.state
  const alle = volgorde(w, g)
  if (
    alle.some((j) => j.state === 'PAUSED') &&
    !alle.some(
      (j) =>
        ['LEASED', 'RUNNING', 'VERIFYING'].includes(j.state) ||
        (j.state === 'QUEUED' &&
          (j.depends ?? []).every((id) => w.state.studio.jobs[id]?.state === 'SUCCEEDED')),
    )
  )
    return 'PAUSED'
  return g.state
}

function takenNaam(ids: string[], taken: Job[]) {
  return ids.map((id) => taken.find((j) => j.id === id)?.label ?? short(id)).join(', ')
}

export function StopGoal({ w, g }: { w: Work; g: Goal }) {
  const [open, setOpen] = useState(false)
  const close = () => setOpen(false)
  return (
    <>
      <button className="stop" disabled={w.busy} onClick={() => setOpen(true)}>
        <Square size={13} /> Opdracht stoppen
      </button>
      {open && (
        <Modal
          title="Deze opdracht stoppen?"
          subtitle={w.state.studio.projects[g.project].name}
          close={close}
        >
          <div className="holdConfirm">
            <strong>{g.prompt}</strong>
            <Note kind="warn">
              Je stopt alle open taken en trekt de bijbehorende goedkeuring in. Opgeslagen bronversies en
              eerdere uitgaven blijven bewaard. Je kunt later een nieuwe opdracht maken.
            </Note>
            <p>Wil je één taak tijdelijk stilzetten, open dan het taakbord.</p>
            <div className="actions">
              <button onClick={close}>Terug</button>
              <button
                className="stop"
                disabled={w.busy}
                onClick={async () => {
                  if (
                    await w.act(async () => {
                      await api('goals/' + g.id + '/cancel', {})
                    }, 'Opdracht gestopt')
                  )
                    close()
                }}
              >
                Alle taken stoppen
              </button>
            </div>
          </div>
        </Modal>
      )}
    </>
  )
}

function Kaart({
  w,
  g,
  taak,
  taken,
  kies,
  close,
}: {
  w: Work
  g: Goal
  taak: Job
  taken: Job[]
  kies: (id: string) => void
  close: () => void
}) {
  const [actie, setActie] = useState<{ taak: Job; sha: string } | null>(null)
  const [fout, zetFout] = useState('')
  const log = w.events.filter((e) => e.project === g.project && e.aggregate_id === taak.id)
  const kinderen = taken.filter((j) => j.parent === taak.id)
  const ouders = taken.filter((j) => taak.parent === j.id)
  const vorige = taken.filter((j) => taak.depends?.includes(j.id))
  const volgende = taken.filter((j) => j.depends?.includes(taak.id))
  const worker = taak.worker && w.state.studio.nodes[taak.worker]
  const runner = taak.runner && w.state.studio.runners[taak.runner]
  const kanWijzigen =
    w.owner &&
    !w.state.studio.stopped &&
    ['QUEUED', 'RUNNING'].includes(g.state) &&
    ['QUEUED', 'LEASED', 'RUNNING', 'PAUSED'].includes(taak.state)
  const pauze = taak.state === 'PAUSED'
  const gewijzigd =
    actie &&
    (actie.taak.updated !== taak.updated ||
      actie.taak.fence !== taak.fence ||
      actie.taak.state !== taak.state ||
      actie.sha !== g.sha)
  const naam = (j: Job) => taken.findIndex((t) => t.id === j.id) + 1 + '. ' + j.label
  async function bevestig() {
    if (!actie || gewijzigd) return
    const j = actie.taak
    const hervat = j.state === 'PAUSED'
    const gelukt = await w.act(
      async () => {
        await api('jobs/' + j.id + (hervat ? '/resume' : '/pause'), {
          goal: g.id,
          commit: actie.sha,
          fence: j.fence,
          updated: j.updated,
          state: j.state,
        })
      },
      hervat ? 'Taak hervat' : 'Taak gepauzeerd',
    )
    setActie(null)
    if (gelukt) close()
    else
      zetFout(
        'De ingreep is geweigerd. Controleer de huidige toewijzing, de termijn en de resterende pogingen.',
      )
  }
  const relaties = (titel: string, lijst: Job[]) =>
    lijst.length > 0 && (
      <div className="boardRelations">
        <h3>{titel}</h3>
        {lijst.map((j) => (
          <button type="button" key={j.id} onClick={() => kies(j.id)}>
            <span>{naam(j)}</span>
            <Badge state={j.state} />
            <ArrowRight size={14} />
          </button>
        ))}
      </div>
    )
  return (
    <Modal title={taak.label} subtitle={label(taak.role) + ' · taak ' + short(taak.id)} close={close}>
      <div className="boardSheet">
        <div className="pair">
          <Badge state={taak.state} />
          <Commit sha={taak.sha || g.sha} />
        </div>
        <p>{taak.reason || 'Deze taak wacht op de voorafgaande stappen en een beschikbare worker.'}</p>
        {taak.state === 'WAITING_QUOTA' && (
          <Note>Wachten tot {fmt(taak.ready_at)}. De termijn en de uitgavenlimiet blijven gelden.</Note>
        )}
        {fout && <div role="alert">{fout}</div>}
        {actie ? (
          <div className="holdConfirm">
            {gewijzigd || !kanWijzigen ? (
              <Note kind="warn">De toestand is veranderd. Controleer de taak opnieuw.</Note>
            ) : (
              <>
                <h3>{pauze ? 'Deze taak hervatten?' : 'Alleen deze taak pauzeren?'}</h3>
                <p>
                  {pauze
                    ? 'Studio plant dezelfde taak opnieuw in zodra de voorgaande stappen zijn afgerond en een worker beschikbaar is.'
                    : 'Een actieve toewijzing vervalt. Volgende stappen wachten op het resultaat. De overige taken kunnen doorgaan.'}
                </p>
                <p>
                  De eindtijd blijft {fmt(g.deadline)}. Van de {g.max_requests} pogingen zijn er {g.used}{' '}
                  gebruikt.
                </p>
              </>
            )}
            <div className="actions">
              <button onClick={() => setActie(null)}>Terug</button>
              {!gewijzigd && kanWijzigen && (
                <button className="primary" onClick={() => void bevestig()} disabled={w.busy}>
                  {pauze ? 'Bevestig hervatten' : 'Bevestig pauze'}
                </button>
              )}
            </div>
          </div>
        ) : (
          kanWijzigen && (
            <div>
              <button
                disabled={w.busy}
                onClick={() => {
                  zetFout('')
                  setActie({ taak, sha: g.sha })
                }}
              >
                {pauze ? (
                  <>
                    <Play size={15} />
                    Taak hervatten
                  </>
                ) : (
                  <>
                    <Pause size={15} />
                    Taak pauzeren
                  </>
                )}
              </button>
            </div>
          )
        )}
        <dl className="boardFacts">
          <dt>Werkpogingen</dt>
          <dd>{taak.attempts} / 3</dd>
          <dt>Bijgewerkt</dt>
          <dd>{fmt(taak.updated)}</dd>
          {taak.worker && (
            <>
              <dt>Laatste worker</dt>
              <dd>{worker ? worker.name : short(taak.worker)}</dd>
            </>
          )}
          {taak.program && (
            <>
              <dt>Programma</dt>
              <dd>
                {programName(taak.program.id)} · {taak.program.version}
              </dd>
            </>
          )}
          {taak.runner && (
            <>
              <dt>Runner</dt>
              <dd>{runner ? runner.name : short(taak.runner)}</dd>
            </>
          )}
        </dl>
        {relaties('Gedelegeerd door', ouders)}
        {relaties('Deeltaken', kinderen)}
        {relaties('Vereiste stappen', vorige)}
        {relaties('Volgende stappen', volgende)}
        {(taak.checks?.length ?? 0) > 0 && (
          <div className="checkList">
            <h3>Controles</h3>
            {taak.checks?.map((c) => (
              <div className="check" key={c.name}>
                <Badge state={c.status} />
                <span>{c.detail}</span>
              </div>
            ))}
          </div>
        )}
        {taak.evidence && (
          <a href={href(taak.evidence)} className="link">
            <Download size={15} />
            Controlebewijs
          </a>
        )}
        <a className="link" href={'/v1/jobs/' + taak.id} download={'taak-' + short(taak.id) + '.json'}>
          <Download size={15} />
          Taakstatus downloaden
        </a>
        <div className="boardLog">
          <h3>Recente gebeurtenissen</h3>
          {log.length === 0 && (
            <small>Deze taak komt nog niet voor in de laatste honderd gebeurtenissen.</small>
          )}
          {log.map((e) => (
            <div key={e.sequence}>
              <time dateTime={e.occurred_at}>{fmt(e.occurred_at)}</time>
              <p>{e.payload.message}</p>
            </div>
          ))}
        </div>
      </div>
    </Modal>
  )
}

export function Board({ w, goals, terug }: { w: Work; goals: Goal[]; terug: () => void }) {
  const [opdracht, selecteer] = useState(goals[0]?.id || '')
  const [id, kies] = useState('')
  const [rijen, schakel] = useState(false)
  const g = goals.find((doel) => doel.id === opdracht) || goals[0]
  if (!g)
    return (
      <Panel>
        <Empty title="Nog geen taken" action={<button onClick={terug}>Naar de werkruimte</button>}>
          Na het starten van een opdracht zie je hier de taken en hun afhankelijkheden.
        </Empty>
      </Panel>
    )
  const taken = volgorde(w, g)
  const gekozen = taken.find((j) => j.id === id)
  const pauzes = taken.filter((j) => j.state === 'PAUSED').length
  function kaart(j: Job) {
    const nr = taken.findIndex((t) => t.id === j.id) + 1
    const deps = j.depends ?? []
    const parent = taken.find((t) => t.id === j.parent)
    const nodig = deps.filter((id) => !taken.some((t) => t.id === id && t.state === 'SUCCEEDED'))
    const wijzer = parent
      ? 'Deeltaak van ' + parent.label
      : deps.length
        ? (nodig.length ? 'Wacht op ' : 'Na ') + takenNaam(nodig.length ? nodig : deps, taken)
        : 'Start van het plan'
    return (
      <div className={'taskCard' + (parent ? ' child' : '')} key={j.id}>
        <span className="cardTop" id={'rol-' + j.id}>
          <b>{String(nr).padStart(2, '0')}</b>
          {label(j.role)}
        </span>
        <button
          className="cardTitle"
          onClick={() => kies(j.id)}
          aria-label={'Taak ' + nr + ' · ' + j.label}
          aria-describedby={'rol-' + j.id + ' volgorde-' + j.id + ' toestand-' + j.id}
        >
          {j.label}
        </button>
        <span className="taskArrow" id={'volgorde-' + j.id}>
          {parent ? <GitBranch size={14} /> : <Workflow size={14} />}
          {wijzer}
        </span>
        <span id={'toestand-' + j.id}>
          <Badge state={j.state} />
        </span>
      </div>
    )
  }
  const volg = rijen ? (
    <ol className="taskSequence">
      {taken.map((j, i) => (
        <li key={j.id}>
          {i > 0 && <ArrowDown aria-hidden="true" size={14} />}
          {kaart(j)}
        </li>
      ))}
    </ol>
  ) : (
    <div className="boardColumns">
      {lijsten.map((titel, i) => {
        const lijst = taken.filter((j) => kolom(j) === i)
        return (
          <section className={'boardLane lane' + i} key={titel} aria-label={titel}>
            <h3>
              {titel}
              <span>{lijst.length}</span>
            </h3>
            {lijst.map(kaart)}
            {!lijst.length && <p>Geen taken</p>}
          </section>
        )
      })}
    </div>
  )
  return (
    <div className="board stack">
      <Panel className="boardHead">
        <h2 className="onlyReader">Taken en afhankelijkheden</h2>
        <div className="boardControls">
          <select
            value={g.id}
            aria-label="Opdracht op taakbord"
            onChange={(e) => {
              selecteer(e.target.value)
              kies('')
            }}
          >
            {goals.map((doel, i) => (
              <option value={doel.id} key={doel.id}>
                {goals.length - i} · {doel.prompt.slice(0, 85)}
              </option>
            ))}
          </select>
          <div className="boardSwitch" role="group" aria-label="Weergave">
            <button aria-pressed={!rijen} onClick={() => schakel(false)}>
              <Columns3 size={15} />
              Bord
            </button>
            <button aria-pressed={rijen} onClick={() => schakel(true)}>
              <ListTree size={15} />
              Volgorde
            </button>
          </div>
        </div>
        <div className="pair">
          <div className="meta">
            <Badge state={toestand(w, g)} />
            <Commit sha={g.sha} />
            <span>
              {taken.filter((j) => j.state === 'SUCCEEDED').length} van {taken.length} taken voltooid
            </span>
            <span>
              {g.used} / {g.max_requests} pogingen
            </span>
            <span>
              <Timer size={14} />
              Tot {fmt(g.deadline)}
            </span>
          </div>
          <button className="link" onClick={terug}>
            Werkruimte openen <ArrowRight size={14} />
          </button>
        </div>
        {pauzes > 0 && (
          <Note kind="warn">
            {pauzes === 1 ? 'Eén taak staat op pauze.' : pauzes + ' taken staan op pauze.'} Open een
            gepauzeerde taak om verder te gaan. De termijn loopt door.
          </Note>
        )}
        {g.reason && <p>{g.reason}</p>}
      </Panel>
      {taken.length ? (
        volg
      ) : (
        <Panel>
          <Empty title="Geen uitvoerbaar plan">Deze opdracht heeft geen ingeplande taken.</Empty>
        </Panel>
      )}
      {gekozen && (
        <Kaart
          key={gekozen.id}
          taak={gekozen}
          taken={taken}
          g={g}
          w={w}
          kies={kies}
          close={() => kies('')}
        />
      )}
    </div>
  )
}
