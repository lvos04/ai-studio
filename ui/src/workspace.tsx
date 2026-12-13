import { Installation } from './installatie'
import { FormFields, fieldError } from './fields'
import { PlanStatus, ProposalDialog, type Proposed } from './proposal'
import { Board, StopGoal, toestand } from './board'
import { Conversation } from './conversation'
import { Repository } from './repository'
import { Signature } from './signature'
import { StageActions } from './staging'
import { Requirements } from './requirements'
import { BrowserEvidence, browserMatches } from './browser'
import { Terminal } from './terminal'
import { Sources } from './editor'
import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from 'react'
import {
  Activity,
  Archive,
  ArrowRight,
  ArrowUp,
  Box,
  Check,
  ChevronRight,
  Circle,
  CircleAlert,
  CircleCheck,
  Download,
  FileArchive,
  FileCheck2,
  FileText,
  FolderGit2,
  GitBranch,
  Layers3,
  ListChecks,
  LoaderCircle,
  MonitorPlay,
  Paperclip,
  Plus,
  Search,
  Server,
  ShieldCheck,
  Timer,
  Workflow,
  X,
  type LucideIcon,
} from 'lucide-react'
import {
  api,
  byDate,
  fmt,
  href,
  label,
  short,
  programName,
  type Field,
  type Goal,
  type Job,
  type Project,
  type StudioEvent,
  type Work,
} from './model'
import {
  Badge,
  Commit,
  CopyText,
  Empty,
  Glyph,
  Header,
  NewProject,
  Note,
  Panel,
  ProjectLink,
  Submit,
} from './common'
type Props = { w: Work }
const running = (g: Goal) =>
  ['QUEUED', 'RUNNING', 'WAITING_QUOTA', 'WAITING_CHILD', 'WAITING_REVIEW'].includes(g.state)
function StepIcon({ state }: { state: string }) {
  const Icon =
    state === 'SUCCEEDED'
      ? CircleCheck
      : state === 'FAILED' || state === 'BLOCKED'
        ? CircleAlert
        : state === 'RUNNING' || state === 'LEASED'
          ? LoaderCircle
          : state === 'VERIFYING'
            ? Timer
            : state === 'CANCELED'
              ? X
              : Circle
  return (
    <Icon
      size={17}
      className={'stepIcon ' + state + (state === 'RUNNING' || state === 'LEASED' ? ' spin' : '')}
    />
  )
}
function More({
  w,
  to,
  text = 'Alles bekijken',
}: {
  w: Work
  to: Parameters<Work['go']>[0]
  text?: string
}) {
  return (
    <button className="link" onClick={() => w.go(to)}>
      {text}
      <ArrowRight size={14} />
    </button>
  )
}
export function Home({ w }: Props) {
  const s = w.state.studio
  const projects = Object.values(s.projects).sort((a, b) => Date.parse(b.updated) - Date.parse(a.updated))
  const goals = Object.values(s.goals).sort(byDate),
    active = goals.filter(running)
  const approval = Object.values(s.approvals).filter((a) => ['PENDING', 'APPROVED'].includes(a.status))
  const releases = Object.values(s.releases).sort(byDate)
  const nodes = Object.values(s.nodes).filter((n) => n.state === 'READY')
  const metrics: [string, number, LucideIcon, Parameters<Work['go']>[0]][] = [
    ['Projecten', projects.length, FolderGit2, 'projecten'],
    ['Actieve opdrachten', active.length, Workflow, 'doelen'],
    ['Te beoordelen', approval.length, ShieldCheck, 'akkoorden'],
    ['Proefuitgaven', releases.length, Archive, 'uitgaven'],
  ]
  const steps: [string, string, boolean, () => void][] = [
    [
      'Maak een project',
      'Kies een nieuw webproject of importeer broncode.',
      projects.length > 0,
      () => w.open('nieuw'),
    ],
    [
      'Koppel de drie workerrollen',
      'Ontwerp, bouw en controle gebruiken elk een eigen identiteit.',
      ['maker', 'ci', 'audit'].every((v) => nodes.some((n) => n.role === v)),
      () => w.go('runners'),
    ],
    [
      'Maak een Linux-runner',
      'Wijs een bouwproces aan je project toe.',
      Object.values(s.runners).some((r) => ['READY', 'BUSY'].includes(r.state)),
      () => (projects.length ? w.open('runner', projects[0].id) : w.open('nieuw')),
    ],
    [
      'Start een opdracht',
      'Kies een recept en volg elke stap tot de proefversie.',
      goals.length > 0,
      () => (projects.length ? w.go('project', projects[0].id) : w.open('nieuw')),
    ],
  ]
  return (
    <>
      <Header
        title="Overzicht"
        sub="Projecten, lopende opdrachten en controles in je werkplaats."
        action={<NewProject w={w} />}
      />
      <div className="metrics">
        {metrics.map(([name, value, Icon, page]) => (
          <button key={page} className={'metric ' + page} onClick={() => w.go(page)}>
            <span>
              <Icon size={17} />
              {name}
            </span>
            <b>{value}</b>
            <ChevronRight size={15} />
          </button>
        ))}
      </div>
      {approval.length > 0 && (
        <button className="callout" onClick={() => w.go('akkoorden')}>
          <ShieldCheck size={21} />
          <span>
            <b>
              {approval.length === 1
                ? 'Een proefversie wacht op je besluit'
                : approval.length + ' proefversies wachten op je besluit'}
            </b>
            <small>Controleer het pakket en de bijbehorende testresultaten.</small>
          </span>
          <ArrowRight size={19} />
        </button>
      )}
      <div className="cols">
        <div className="stack large">
          {w.owner && (!projects.length || !goals.length) && (
            <Panel className="welcome">
              <div className="welcomeHead">
                <div>
                  <div className="eyebrow">EERSTE STAPPEN</div>
                  <h2>Richt je werkplaats in</h2>
                  <p>Van een leeg project naar een lokaal getest webpakket.</p>
                </div>
                <div className="tally">
                  {steps.filter((v) => v[2]).length} / {steps.length}
                </div>
              </div>
              <div className="steps">
                {steps.map(([name, desc, done, action], i) => (
                  <button key={name} onClick={action}>
                    <span className={'num ' + (done ? 'done' : '')}>
                      {done ? <Check size={15} /> : i + 1}
                    </span>
                    <span>
                      <b>{name}</b>
                      <small>{desc}</small>
                    </span>
                    <ChevronRight size={16} />
                  </button>
                ))}
              </div>
            </Panel>
          )}
          {projects.length > 0 && (
            <Panel title="Recent werk" action={<More w={w} to="projecten" />}>
              <div className="list">
                {projects.slice(0, 5).map((p) => (
                  <div key={p.id} className="row">
                    <ProjectLink p={p} w={w} />
                    <div className="push">
                      <Commit sha={p.sha} />
                      <Badge state={goals.find((g) => g.project === p.id)?.state ?? p.git} />
                    </div>
                  </div>
                ))}
              </div>
            </Panel>
          )}
          {goals.length > 0 && (
            <Panel title="Laatste opdrachten" action={<More w={w} to="doelen" />}>
              {goals.slice(0, 3).map((g) => (
                <GoalRow key={g.id} g={g} w={w} />
              ))}
            </Panel>
          )}
          {!w.owner && !projects.length && <Empty title="Geen toegankelijke projecten" />}
        </div>
        <div className="stack large">
          <Panel title="Werkplaats" action={<span className="eyebrow">LOKAAL</span>}>
            <div className="facts">
              <div>
                <span>
                  <GitBranch size={16} />
                  Git
                </span>
                <b>
                  {!w.state.forgejo
                    ? 'Lokale Git'
                    : w.healthError
                      ? 'Status onbekend'
                      : w.health?.forgejo === 'BLOCKED'
                        ? 'Niet bereikbaar'
                        : 'Forgejo'}
                </b>
              </div>
              {w.owner && (
                <>
                  <div>
                    <span>
                      <Server size={16} />
                      Workers online
                    </span>
                    <b>{nodes.length}</b>
                  </div>
                  <div>
                    <span>
                      <Box size={16} />
                      Vrije runners
                    </span>
                    <b>{Object.values(s.runners).filter((r) => r.state === 'READY').length}</b>
                  </div>
                </>
              )}
              <div>
                <span>
                  <ShieldCheck size={16} />
                  Extra budget
                </span>
                <b>€ 0,00</b>
              </div>
            </div>
            {w.owner && (
              <div className="panelFoot">
                <More w={w} to="runners" text="Runners beheren" />
              </div>
            )}
          </Panel>
          <Panel title="Activiteit" action={<More w={w} to="logboek" text="Logboek" />}>
            <Timeline log={w.events.slice(0, 6)} w={w} />
          </Panel>
        </div>
      </div>
    </>
  )
}
export function Projects({ w }: Props) {
  const [q, setQ] = useState('')
  const projects = Object.values(w.state.studio.projects)
    .filter((p) => p.name.toLocaleLowerCase().includes(q.toLocaleLowerCase()))
    .sort(byDate)
  return (
    <>
      <Header
        title="Projecten"
        sub="Open een werkruimte of voeg een gecontroleerde bron toe."
        action={<NewProject w={w} />}
      />
      <div className="filter">
        <Search size={17} />
        <input
          aria-label="Project zoeken"
          value={q}
          placeholder="Zoek op projectnaam"
          onChange={(e) => setQ(e.target.value)}
        />
      </div>
      {projects.length ? (
        <div className="grid">
          {projects.map((p) => (
            <Panel key={p.id} className="tile">
              <ProjectLink p={p} w={w} />
              <div className="pair">
                <span>{p.files.length} bestanden</span>
                {p.origin_commit && (
                  <span className="meta">
                    Bron {p.origin_id} <Commit sha={p.origin_commit} />
                  </span>
                )}
                <Commit sha={p.sha} />
              </div>
              <div className="pair">
                <Badge state={p.git} />
                <small>{fmt(p.updated)}</small>
              </div>
            </Panel>
          ))}
        </div>
      ) : (
        <Panel>
          <Empty
            title={q ? 'Geen resultaten' : 'Nog geen projecten'}
            action={!q ? <NewProject w={w} /> : null}
          >
            {q
              ? 'Probeer een andere zoekterm.'
              : 'Een nieuw webproject heeft nog geen bronbestanden nodig.'}
          </Empty>
        </Panel>
      )}
    </>
  )
}
function GoalRow({ g, w }: { g: Goal; w: Work }) {
  const s = w.state.studio,
    p = s.projects[g.project]
  const steps = (g.plan ?? []).map((id) => s.jobs[id])
  return (
    <button className="goalRow" onClick={() => w.go('project', g.project)}>
      <span className="goalTop">
        <span>
          <small>
            {p.name} · {fmt(g.created)}
          </small>
          <b>{g.prompt}</b>
        </span>
        <Badge state={toestand(w, g)} />
      </span>
      {!!steps.length && (
        <span className="rail">
          {steps.map((j) => (
            <i key={j.id} className={j.state} title={j.label + ' · ' + label(j.state)} />
          ))}
          <small>
            {steps.filter((j) => j.state === 'SUCCEEDED').length} / {steps.length}
          </small>
        </span>
      )}
    </button>
  )
}
export function Goals({ w }: Props) {
  const [filter, set] = useState('alle')
  const all = Object.values(w.state.studio.goals).sort(byDate)
  const list = all.filter(
    (g) => filter === 'alle' || (filter === 'actief' ? running(g) : g.state === filter),
  )
  return (
    <>
      <Header
        title="Opdrachten"
        sub="Elke opdracht heeft een eigen bronversie, budget en controlepad."
        action={
          <button onClick={() => w.go('projecten')}>
            <FolderGit2 size={16} />
            Project kiezen
          </button>
        }
      />
      <Tabs
        value={filter}
        set={set}
        items={{
          alle: 'Alle',
          actief: 'Actief',
          WAITING_APPROVAL: 'Akkoord nodig',
          WAITING_REVIEW: 'Functieproef',
          BLOCKED: 'Geblokkeerd',
          FAILED: 'Mislukt',
          SUCCEEDED: 'Voltooid',
        }}
      />
      <Panel>
        {list.length ? (
          list.map((g) => <GoalRow key={g.id} g={g} w={w} />)
        ) : (
          <Empty title="Geen opdrachten in deze selectie" icon={Workflow}>
            Start een opdracht in de werkruimte van een project.
          </Empty>
        )}
      </Panel>
    </>
  )
}
function Tabs({
  value,
  set,
  items,
}: {
  value: string
  set: (x: string) => void
  items: Record<string, string>
}) {
  return (
    <div className="tabs">
      {Object.entries(items).map(([v, name]) => (
        <button key={v} onClick={() => set(v)} aria-pressed={value === v}>
          {name}
        </button>
      ))}
    </div>
  )
}
function Timeline({ log, w, full = false }: { log: StudioEvent[]; w: Work; full?: boolean }) {
  if (!log.length) return <Empty title="Nog geen gebeurtenissen" icon={Activity} />
  return (
    <div className={'timeline ' + (full ? 'full' : '')}>
      {log.map((e) => (
        <div key={e.sequence} className="event">
          <i />
          <div>
            <p>{e.payload.message}</p>
            <small>
              {fmt(e.occurred_at)}
              {e.project && ' · ' + (w.state.studio.projects[e.project]?.name ?? short(e.project))}
              {full ? ' · ' + e.type + ' · #' + e.sequence : ''}
            </small>
          </div>
        </div>
      ))}
    </div>
  )
}
export function Logbook({ w }: Props) {
  const [p, setP] = useState(''),
    [q, setQ] = useState('')
  const log = w.events.filter(
    (e) =>
      (!p || e.project === p) &&
      [e.payload.message, e.type].join(' ').toLowerCase().includes(q.toLowerCase()),
  )
  return (
    <>
      <Header title="Logboek" sub="De laatste honderd gebeurtenissen, met tijden in Amsterdam." />
      <div className="toolbar">
        <div className="filter">
          <Search size={16} />
          <input
            aria-label="Logboek doorzoeken"
            value={q}
            placeholder="Zoeken in gebeurtenissen"
            onChange={(e) => setQ(e.target.value)}
          />
        </div>
        <select aria-label="Projectfilter" value={p} onChange={(e) => setP(e.target.value)}>
          <option value="">Alle projecten</option>
          {Object.values(w.state.studio.projects).map((o) => (
            <option key={o.id} value={o.id}>
              {o.name}
            </option>
          ))}
        </select>
      </div>
      <Panel>
        <Timeline log={log} w={w} full />
      </Panel>
    </>
  )
}
async function extract(file: File) {
  if (file.size > 4 * 1024 * 1024) throw Error('Kies een bestand van maximaal 4 MiB.')
  if (!/\.(?:pdf|md|txt)$/i.test(file.name))
    throw Error('Kies een bestand met PDF, Markdown of tekst (.pdf, .md of .txt).')
  if (file.name.toLowerCase().endsWith('.pdf')) {
    const pdf = await import('pdfjs-dist')
    pdf.GlobalWorkerOptions.workerSrc = '/assets/pdf.worker.min.mjs'
    const task = pdf.getDocument({
      data: new Uint8Array(await file.arrayBuffer()),
      useSystemFonts: false,
      disableFontFace: true,
      enableXfa: false,
    })
    try {
      const doc = await task.promise.catch(() => {
        throw Error('Kies een leesbare PDF zonder wachtwoord.')
      })
      if (doc.numPages > 64) throw Error('Kies een document met maximaal 64 pagina’s.')
      let text = ''
      for (let p = 1; p <= doc.numPages; p++) {
        const page = await doc.getPage(p)
        const content = await page.getTextContent()
        text +=
          content.items.map((i) => ('str' in i ? i.str + (i.hasEOL ? '\n' : ' ') : '')).join('') + '\n'
        page.cleanup()
        if (text.length > 160000) throw Error('Selecteer een korter fragment.')
      }
      return text
    } finally {
      await task.destroy()
    }
  }
  try {
    const source = new TextDecoder('utf-8', { fatal: true }).decode(await file.arrayBuffer())
    if (!source.includes('\0')) return source
  } catch {
    // De gebruiker krijgt dezelfde lokale melding bij ongeldige tekstbytes.
  }
  throw Error('Kies een leesbaar tekstbestand in UTF-8.')
}
function PlanInput({ onSelect }: { onSelect: (v: string) => void }) {
  const [text, setText] = useState(''),
    [pending, setPending] = useState(false),
    [error, setError] = useState(''),
    [selected, setSelected] = useState('')
  const plan = useRef<HTMLTextAreaElement>(null)
  const aanwijzing = useId()
  const aantal = useMemo(() => {
    let n = 0
    for (let i = 0; i < selected.length; n++) i += selected.codePointAt(i)! > 0xffff ? 2 : 1
    return n
  }, [selected])
  useEffect(() => {
    const el = plan.current
    if (!el) return
    // Bij de native readonly-modus valt de toetsenbordselectie in sommige
    // browsers weg. Blokkeer bewerkingen, maar behoud de normale cursor.
    const blokkeer = (e: InputEvent) => e.preventDefault()
    const select = () => {
      if (el.value !== text) {
        // Ook niet-annuleerbare wijzigingen mogen de brontekst niet aanpassen.
        el.value = text
        setSelected('')
        return
      }
      setSelected(text.slice(el.selectionStart, el.selectionEnd).trim())
    }
    el.value = text
    el.addEventListener('beforeinput', blokkeer)
    el.addEventListener('input', select)
    el.addEventListener('selectionchange', select)
    if (text.length <= 900 && Array.from(text).length <= 450) {
      el.focus()
      el.select()
      select()
    }
    return () => {
      el.removeEventListener('beforeinput', blokkeer)
      el.removeEventListener('input', select)
      el.removeEventListener('selectionchange', select)
    }
  }, [text])
  return (
    <>
      <label className="fileButton">
        <Paperclip size={15} />
        {pending ? 'Lezen…' : 'Plan lezen'}
        <input
          type="file"
          accept=".pdf,.md,.txt"
          disabled={pending}
          onChange={async (e) => {
            const file = e.target.files?.[0]
            if (!file) return
            // Een selectie hoort altijd bij het getoonde document.
            setSelected('')
            setText('')
            setError('')
            setPending(true)
            e.target.value = ''
            try {
              const source = await extract(file)
              if (!source.trim()) throw Error('Geen leesbare tekst gevonden.')
              setText(source)
            } catch (e) {
              setError((e as Error).message)
            } finally {
              setPending(false)
            }
          }}
        />
      </label>
      {error && (
        <div role="alert" className="error">
          {error}
        </div>
      )}
      {text && (
        <section className="sourcePlan">
          <div className="pair">
            <b>Maak een selectie</b>
            <button
              type="button"
              className="icon"
              aria-label="Plan sluiten"
              onClick={() => {
                setSelected('')
                setText('')
              }}
            >
              <X size={15} />
            </button>
          </div>
          <p id={aanwijzing}>
            Het bestand blijft in je browser. Selecteer een eis van maximaal 450 tekens.
          </p>
          <textarea
            ref={plan}
            aria-readonly="true"
            spellCheck={false}
            autoComplete="off"
            autoCorrect="off"
            inputMode="none"
            rows={7}
            aria-label="Brondocument"
            aria-describedby={aanwijzing}
            defaultValue={text}
            onSelect={(e) =>
              setSelected(text.slice(e.currentTarget.selectionStart, e.currentTarget.selectionEnd).trim())
            }
          />
          <p className={aantal > 450 ? 'error' : 'fine'} role="status">
            {aantal > 450
              ? `Je hebt ${aantal} tekens gekozen. Kort de selectie in tot 450.`
              : `${aantal} van 450 tekens gekozen`}
          </p>
          <button
            type="button"
            disabled={pending || !selected || aantal > 450}
            onClick={() => {
              onSelect(selected)
              setText('')
              setSelected('')
            }}
          >
            Eis toevoegen
          </button>
        </section>
      )}
    </>
  )
}
function Composer({ p, w, pending, last }: { p: Project; w: Work; pending: boolean; last?: Goal }) {
  const [prompt, setPrompt] = useState(!last && p.starter ? p.starter.goal : ''),
    [recipe, setRecipe] = useState(
      p.source !== 'nieuw' ? 'bestaand' : last?.fields ? 'register' : (p.starter?.recipe ?? 'taken'),
    )
  const [fields, setFields] = useState<Field[]>(
    last?.fields ??
      p.starter?.fields ?? [
        { label: 'Naam', kind: 'tekst' },
        { label: 'Aantal', kind: 'aantal' },
      ],
  )
  const problem = recipe === 'register' ? fieldError(fields) : ''
  const [reqs, setReqs] = useState<string[]>([]),
    [minutes, setMinutes] = useState(60),
    [limit, setLimit] = useState(16),
    [advice, setAdvice] = useState(false),
    [buildImage, setBuildImage] = useState(false),
    [browser, setBrowser] = useState(false),
    [manual, setManual] = useState(false),
    [designer, setDesigner] = useState('')
  const [proposal, setProposal] = useState<Proposed & { input: string }>()
  const [viewPlan, setViewPlan] = useState(false)
  const emptyCommand = /^\/(doel|goal)$/.test(prompt.trim())
  const browserRecept = p.target === 'web' && p.source === 'nieuw' && recipe !== 'bestaand'
  const browserWorker =
    browserRecept &&
    Object.values(w.state.studio.nodes).some(
      (n) =>
        n.role === 'audit' &&
        !!n.browser_contract &&
        n.state === 'READY' &&
        (!n.project || n.project === p.id),
    )
  const profiles = Object.values(w.state.local_programs || {})
  const members = Object.values(w.state.studio.nodes).filter(
    (n) => n.project === p.id && n.state === 'READY' && n.program,
  )
  const pairs = profiles.flatMap((a) =>
    profiles
      .filter(
        (b) =>
          a.id !== b.id &&
          members.some((n) => n.role === 'maker' && n.program?.id === a.id) &&
          members.some((n) => n.role === 'audit' && n.program?.id === b.id),
      )
      .map((b) => ({ designer: a.id, editor: b.id })),
  )
  const duo = pairs.find((d) => d.designer === designer)
  const localAvailable = !!profiles.length && p.target === 'web' && p.source === 'nieuw'
  const target = w.state.targets.find((t) => t.id === p.target)
  const activeRunner = Object.values(w.state.studio.runners).some(
    (r) => r.project === p.id && ['READY', 'BUSY', 'VERIFYING'].includes(r.state),
  )
  const request = {
    project: p.id,
    commit: p.sha,
    goal: prompt,
    recipe,
    fields: recipe === 'register' ? fields : undefined,
    requirements: reqs,
    require_review: manual || !!duo,
    duo,
    build_image: buildImage,
    browser,
    advice,
    minutes,
    max_requests: limit,
    budget: 0,
    provider: 'lokaal',
  }
  const input = JSON.stringify(request)
  const stale = !!proposal && proposal.input !== input
  const unavailable =
    !prompt.trim() ||
    !!problem ||
    emptyCommand ||
    (!!designer && !duo) ||
    (browser && !browserWorker) ||
    pending ||
    w.state.studio.stopped ||
    ['BLOCKED', 'DIVERGED'].includes(p.git)
  async function preview() {
    if (unavailable) return
    await w.act(async () => {
      const result = await api<Proposed>('goals/proposal', request)
      setProposal({ ...result, input })
      setViewPlan(true)
    })
  }
  async function send(e: FormEvent) {
    e.preventDefault()
    if (unavailable || stale) return
    setViewPlan(false)
    const ok = await w.act(
      async () => {
        await api(recipe === 'bestaand' ? 'builds' : 'goals', { ...request, plan_sha256: proposal?.sha256 })
      },
      target?.id === 'web' ? 'Opdracht ingepland' : 'Blokkade vastgelegd',
    )
    if (ok) {
      setProposal(undefined)
      setPrompt('')
      setReqs([])
    }
  }
  return (
    <form className="panel compose" onSubmit={send}>
      <div className="pair">
        <h2>
          <Workflow size={19} />
          Nieuwe opdracht
        </h2>
        <span className="muted">Lokaal · € 0</span>
      </div>
      {target?.id !== 'web' && <Note kind="warn">{target?.reason}</Note>}
      {w.state.studio.stopped ? (
        <Note kind="warn">De planning is gestopt. Hervat de planning voordat je een opdracht start.</Note>
      ) : pending ? (
        last?.state === 'WAITING_APPROVAL' && last.approval ? (
          <Note>
            Beoordeel eerst de vorige versie om een nieuwe opdracht te starten.{' '}
            <button type="button" className="link" onClick={() => w.open('controle', last.approval)}>
              Vorige versie beoordelen
            </button>
          </Note>
        ) : (
          <Note>Er is al een opdracht actief voor dit project. Volg de voortgang op het taakbord.</Note>
        )
      ) : ['BLOCKED', 'DIVERGED'].includes(p.git) ? (
        <Note kind="warn">Herstel eerst de Git-synchronisatie op het tabblad Git.</Note>
      ) : null}
      <label className="prompt">
        {!/^\/(doel|goal)(?:\s|$)/.test(prompt.trimStart()) && <span>/doel</span>}
        <textarea
          required
          name="prompt"
          aria-label="Opdracht"
          maxLength={1000}
          rows={3}
          value={prompt}
          onChange={(e) => setPrompt(e.target.value)}
          placeholder={
            p.source === 'nieuw'
              ? 'Beschrijf waar je webapp voor is…'
              : 'Beschrijf wat je wilt controleren…'
          }
        />
      </label>
      {emptyCommand && (
        <p className="fine" role="status">
          Schrijf na /doel of /goal wat je wilt maken.
        </p>
      )}
      {reqs.map((r, i) => (
        <div className="requirement" key={i}>
          <code>E{i + 1}</code>
          <span>{r}</span>
          <button
            type="button"
            className="icon"
            onClick={() => setReqs(reqs.filter((_, idx) => idx !== i))}
            aria-label="Eis verwijderen"
          >
            <X size={14} />
          </button>
        </div>
      ))}
      {recipe === 'register' && <FormFields fields={fields} change={setFields} error={problem} />}
      <div className="composeTools">
        <select aria-label="Bouwrecept" value={recipe} onChange={(e) => setRecipe(e.target.value)}>
          {(p.source !== 'nieuw'
            ? ['bestaand']
            : p.target === 'web'
              ? ['taken', 'teller', 'pagina', 'register']
              : ['taken', 'teller', 'pagina']
          ).map((v) => (
            <option key={v} value={v}>
              {label(v)}
            </option>
          ))}
        </select>
        {reqs.length < 12 && <PlanInput onSelect={(r) => setReqs([...reqs, r])} />}
        <div className="spacer" />
        <button type="button" className="ghost seePlan" disabled={unavailable || w.busy} onClick={preview}>
          <FileCheck2 size={16} /> {stale ? 'Voorstel bijwerken' : 'Bekijk voorstel'}
        </button>
        <Submit disabled={unavailable || stale} busy={w.busy}>
          Start opdracht
          <ArrowUp size={16} />
        </Submit>
      </div>
      {proposal && (
        <PlanStatus digest={proposal.sha256} stale={stale} forget={() => setProposal(undefined)} />
      )}
      {proposal && viewPlan && (
        <ProposalDialog
          value={proposal}
          close={() => setViewPlan(false)}
          stale={stale}
          disabled={unavailable || w.busy}
        />
      )}
      <p className="fine">
        {p.source === 'nieuw'
          ? duo
            ? 'Het recept bepaalt de functies. De lokale programma’s verzorgen de tekst en accentkleur.'
            : 'Het gekozen recept bepaalt de functies. De opdracht wordt de beschrijving in de webapp.'
          : 'De bron blijft ongewijzigd. De bouw neemt alleen statische webbestanden op.'}
      </p>
      <details>
        <summary>
          <ChevronRight size={14} />
          Grenzen en eisen
        </summary>
        <div className="twocol">
          <label>
            Maximale looptijd in minuten
            <input
              type="number"
              value={minutes}
              onChange={(e) => setMinutes(Number(e.target.value))}
              min={1}
              max={720}
            />
          </label>
          <label>
            Maximale taakpogingen
            <input
              type="number"
              value={limit}
              onChange={(e) => setLimit(Number(e.target.value))}
              min={advice || designer ? 7 : 5}
              max={64}
            />
          </label>
        </div>
        {localAvailable && (
          <>
            <label>
              Tekst en kleur
              <select
                aria-label="Tekst en kleur"
                value={designer}
                onChange={(e) => {
                  setDesigner(e.target.value)
                  if (e.target.value) {
                    setAdvice(false)
                    setLimit(Math.max(7, limit))
                  }
                }}
              >
                <option value="">Standaardrecept</option>
                {designer && !duo && (
                  <option value={designer} disabled>
                    Worker niet beschikbaar
                  </option>
                )}
                {pairs.map((pr) => (
                  <option key={pr.designer} value={pr.designer}>
                    {programName(pr.designer)} ontwerpt · {programName(pr.editor)} leest tegen
                  </option>
                ))}
              </select>
            </label>
            <p className="fine">
              {!pairs.length || (designer && !duo)
                ? 'Koppel voor lokale redactie twee verschillende programma’s aan dit project met de rollen Ontwerper en Controleur.'
                : duo
                  ? 'Beide programma’s verwerken de opdracht en eisen offline. Alleen de tegenlezer ontvangt het ontwerp. Een projectbeoordelaar toetst de functies.'
                  : 'Kies optioneel twee offlineprogramma’s voor een ontwerp en een controle.'}
            </p>
          </>
        )}
        {target?.id === 'web' && (
          <label className="tick">
            <input
              type="checkbox"
              disabled={!!designer}
              checked={advice}
              onChange={(e) => setAdvice(e.target.checked)}
            />
            <span>Extra bronadvies aanvragen</span>
          </label>
        )}
        {advice && (
          <p className="fine">
            Een aparte controleur inventariseert de bestanden vóór de uitvoering. Hiervoor zijn minstens
            zeven taakpogingen nodig.
          </p>
        )}
        {browserRecept && (
          <>
            <label className="tick">
              <input
                type="checkbox"
                checked={browser}
                disabled={!browserWorker && !browser}
                onChange={(e) => setBrowser(e.target.checked)}
              />
              <span>Automatische browserproef vereisen</span>
            </label>
            <p className="fine">
              {browserWorker
                ? 'De controleworker bedient het webrecept met Playwright op twee breedtes. Zonder beide metingen en schermbeelden blijft de uitgifte geblokkeerd.'
                : browser
                  ? 'De browserworker is weggevallen. Herstel de verbinding of schakel de proef uit om het plan aan te passen.'
                  : 'Koppel voor deze proef een controleworker met het browserprofiel.'}
            </p>
          </>
        )}
        {target?.id === 'web' && w.state.image_available && (
          <label className="tick">
            <input type="checkbox" checked={buildImage} onChange={(e) => setBuildImage(e.target.checked)} />
            <span>Ook als Linux-image bouwen</span>
          </label>
        )}
        {buildImage && (
          <p className="fine">
            Een vast OCI-recept voor amd64 voegt een webdienst en een softwarelijst toe. Download na
            goedkeuring. Geen publicatie of installatie.
          </p>
        )}
        <label className="tick">
          <input
            type="checkbox"
            disabled={!!designer}
            checked={!!designer || manual}
            onChange={(e) => setManual(e.target.checked)}
          />
          <span>Afzonderlijke functieproef verplicht</span>
        </label>
        {(manual || designer) && (
          <p className="fine">
            Voeg in Instellingen een projectbeoordelaar toe. Deze toetst elke eis vóór de uitgifte.
          </p>
        )}
        <small>
          Controleer inhoudelijke eisen ook zelf in de preview. De lokale tests controleren techniek en
          herbouw.
        </small>
      </details>
      {target?.id === 'web' && !activeRunner && (
        <div className="addRunner">
          <span>De bouw wacht op een projectrunner.</span>
          <button className="link" type="button" onClick={() => w.open('runner', p.id)}>
            <Plus size={14} />
            Runner maken
          </button>
        </div>
      )}
    </form>
  )
}

function JobDetail({ j }: { j: Job }) {
  return (
    <details className="job">
      <summary>
        <StepIcon state={j.state} />
        <span>
          <b>{j.label}</b>
          <small>
            {j.parent && 'Deeltaak · '}
            {label(j.role)}
            {j.program && ' · ' + programName(j.program.id) + ' ' + j.program.version + ' offline'}
            {j.attempts > 0 ? ' · poging ' + j.attempts : ''}
          </small>
        </span>
        <Badge state={j.state} />
        <ChevronRight size={16} />
      </summary>
      <div className="jobBody">
        <p>{j.reason || 'Wacht op de vorige stap en beschikbare capaciteit.'}</p>
        {j.last_fault && <small>Laatst gemelde storing · {label(j.last_fault)}</small>}
        {j.state === 'WAITING_QUOTA' && (
          <p>
            Opnieuw proberen vanaf <time dateTime={j.ready_at}>{fmt(j.ready_at)}</time>
          </p>
        )}
        <div className="meta">
          <Commit sha={j.sha ?? ''} />
          <span>Taak {short(j.id)}</span>
          {j.parent && (
            <span>
              Voor taak {short(j.parent)} · niveau {j.depth}
            </span>
          )}
          {j.worker && <span>Worker {short(j.worker)}</span>}
        </div>
        {j.checks?.map((c) => (
          <div key={c.name} className="check">
            <Badge state={c.status} />
            <span>{c.detail}</span>
          </div>
        ))}
        {j.evidence && (
          <a href={href(j.evidence)} className="link">
            <Download size={15} />
            Controlebewijs
          </a>
        )}
      </div>
    </details>
  )
}
function Pipeline({
  w,
  g,
  review,
  inPreview = false,
}: {
  w: Work
  g: Goal
  review: () => void
  inPreview?: boolean
}) {
  const s = w.state.studio
  const jobs = [...(g.extra ?? []), ...(g.plan ?? [])].map((id) => s.jobs[id])
  function withAdvice(j: Job): Job[] {
    return [
      j,
      ...Object.values(s.jobs)
        .filter((c) => !c.program && c.parent === j.id && c.goal === g.id && c.depth === j.depth + 1)
        .flatMap(withAdvice),
    ]
  }
  const current =
    jobs
      .flatMap(withAdvice)
      .find((j) => j.state === 'QUEUED' || j.state === 'LEASED' || j.state === 'RUNNING') ??
    jobs.find((j) => j.state !== 'SUCCEEDED')
  const needsNode =
    current &&
    toestand(w, g) !== 'PAUSED' &&
    current.state === 'QUEUED' &&
    !Object.values(s.nodes).some(
      (n) =>
        n.role === current.role &&
        n.program?.id === current.program?.id &&
        (current.kind !== 'review' || !g.browser_contract || n.browser_contract === g.browser_contract) &&
        n.state === 'READY' &&
        (!n.project || n.project === g.project),
    )
  return (
    <Panel className="pipeline">
      <div className="sectionTop">
        <div className="pair">
          <div className="eyebrow">
            {label(g.recipe)} · {fmt(g.created)}
          </div>
          <Badge state={toestand(w, g)} />
        </div>
        <h2>{g.prompt}</h2>
        <div className="meta">
          <Commit sha={g.sha} />
          <span>
            <ListChecks size={15} />
            {jobs.filter((j) => j.state === 'SUCCEEDED').length} van {jobs.length} stappen
          </span>
          <span>
            {g.used} / {g.max_requests} pogingen
          </span>
        </div>
      </div>
      {g.build_image && <div className="imageInfo">Inclusief Linux-image · amd64</div>}
      {g.design && (
        <div className="localResult">
          <small>Ontwerp · {g.design.accent}</small>
          <h3>{g.design.title}</h3>
          <p>{g.design.intro}</p>
          {g.editing && (
            <p>
              <b>{g.editing.accepted ? 'Tegengelezen' : 'Afgewezen'}</b> · {g.editing.observation}
            </p>
          )}
        </div>
      )}
      <Requirements w={w} g={g} />
      {g.browser_contract && <BrowserEvidence key={g.id} goal={g} />}
      <div className="pipeSteps">
        {jobs
          .flatMap((j) => withAdvice(j))
          .map((j) => (
            <JobDetail j={j} key={j.id} />
          ))}
      </div>
      {g.reason && (
        <div className="panelFoot">
          <p>{g.reason}</p>
        </div>
      )}
      {w.owner && running(g) && (
        <div className="panelFoot pair">
          {needsNode ? (
            <button className="link" onClick={() => w.go('runners')}>
              Koppel de rol {label(current.role)} <ArrowRight size={14} />
            </button>
          ) : (
            <span>Tot {fmt(g.deadline)}</span>
          )}
          <StopGoal w={w} g={g} />
        </div>
      )}
      {hasPreview(w, g) && (
        <div className="panelFoot actions">
          <button onClick={review}>
            {inPreview ? <FolderGit2 size={16} /> : <MonitorPlay size={16} />}
            {inPreview
              ? 'Terug naar werkruimte'
              : g.state === 'SUCCEEDED'
                ? 'Bekijk deze versie'
                : 'Bekijk preview'}
          </button>
          {w.owner && g.state === 'WAITING_APPROVAL' && g.approval && (
            <button className="primary" onClick={() => w.open('controle', g.approval)}>
              <ShieldCheck size={16} />
              Beoordelen
            </button>
          )}
        </div>
      )}
    </Panel>
  )
}
function hasPreview(w: Work, g: Goal) {
  const s = w.state.studio
  if (
    s.stopped ||
    !g.artifact ||
    !g.digest ||
    (g.browser_contract && !browserMatches(g)) ||
    g.plan?.length !== 5 ||
    !['WAITING_REVIEW', 'WAITING_APPROVAL', 'SUCCEEDED'].includes(g.state)
  )
    return false
  const jobs = g.plan.map((id) => s.jobs[id])
  return (
    jobs.every(
      (j, i) =>
        j?.goal === g.id &&
        j.project === g.project &&
        j.state === 'SUCCEEDED' &&
        j.evidence &&
        (i === 0 || j.sha === g.sha),
    ) &&
    !!jobs[4].worker &&
    jobs[4].worker !== jobs[1].worker &&
    jobs[4].worker !== jobs[2].worker
  )
}

function Preview({ g, versions, select }: { g: Goal; versions: Goal[]; select: (id: string) => void }) {
  const [mobile, setMobile] = useState(false)
  return (
    <Panel
      title="Preview"
      action={
        <button className="ghost" onClick={() => setMobile(!mobile)}>
          {mobile ? 'Volledige breedte' : 'Mobiele breedte'}
        </button>
      }
    >
      <div className="previewChoice">
        <label>
          Getoetste versie
          <select value={g.id} onChange={(e) => select(e.target.value)}>
            {versions.map((item, index) => (
              <option value={item.id} key={item.id}>
                {index === 0 ? 'Nieuwste · ' : ''}
                {short(item.sha)} · {item.prompt.slice(0, 84)}
              </option>
            ))}
          </select>
        </label>
        <span className="meta">
          <Commit sha={g.sha} />
          <Badge state={g.state} />
        </span>
      </div>
      <div className={'preview ' + (mobile ? 'narrow' : '')}>
        <iframe
          key={g.id}
          title="Voorbeeld van het webpakket"
          sandbox="allow-scripts"
          referrerPolicy="no-referrer"
          src={'/v1/goals/' + g.id + '/preview'}
        />
      </div>
      <div className="panelFoot">
        <p>
          {g.recipe === 'bestaand'
            ? 'Scripts en externe bronnen zijn geblokkeerd voor geïmporteerde pagina’s.'
            : 'Dit is het getoetste pakket. Bewerkingen in de preview verdwijnen bij herladen.'}
        </p>
      </div>
    </Panel>
  )
}
export function Workspace({ w }: Props) {
  const [tab, setTab] = useState('werk')
  const [selectedVersion, selectVersion] = useState('')
  const s = w.state.studio,
    p = s.projects[w.selection]
  if (!p)
    return (
      <Panel>
        <Empty
          title="Project niet gevonden"
          action={<button onClick={() => w.go('projecten')}>Naar projecten</button>}
        />
      </Panel>
    )
  const goals = Object.values(s.goals)
    .filter((g) => g.project === p.id)
    .sort(byDate)
  const active = goals.some((g) => running(g) || g.state === 'WAITING_APPROVAL')
  const previews = goals.filter((g) => hasPreview(w, g))
  const preview = selectedVersion ? previews.find((g) => g.id === selectedVersion) : previews[0]
  const can = Object.values(s.runners).filter(
    (r) => r.project === p.id && ['READY', 'BUSY', 'VERIFYING'].includes(r.state),
  ).length
  const plan = (item: Goal) => {
    selectVersion(item.id)
    setTab('preview')
    window.scrollTo(0, 0)
  }
  return (
    <>
      <Header
        title={p.name}
        kicker={
          <button className="link" onClick={() => w.go('projecten')}>
            Projecten <ChevronRight size={14} />
            {w.state.targets.find((t) => t.id === p.target)?.name}
          </button>
        }
        sub={
          <span className="meta">
            <Badge state={p.git} />
            <Commit sha={p.sha} />
            <span>{p.files.length} bestanden</span>
            {p.origin_commit && (
              <span className="meta">
                Bron {p.origin_id} <Commit sha={p.origin_commit} />
              </span>
            )}
          </span>
        }
        action={
          <>
            <a className="button" href={'/v1/projects/' + p.id + '/summary'} download>
              <FileText size={16} />
              Projectrapport
            </a>
            <a className="link" href={'/v1/projects/' + p.id + '/report'}>
              <Download size={15} />
              Rapport als JSON
            </a>
          </>
        }
      />
      {p.git === 'DIVERGED' && (
        <Note kind="warn">
          De beveiliging of Git-referentie is gewijzigd. Controleer de oorspronkelijke branch en rechten in
          Forgejo. Studio controleert automatisch opnieuw.
        </Note>
      )}
      {p.git === 'BLOCKED' && (
        <div className="alertBox">
          <Note kind="warn">
            Forgejo heeft de commit nog niet bevestigd. Controleer de instellingen en de branch.
            {w.owner && (
              <button
                className="link"
                onClick={() =>
                  void w.act(async () => {
                    await api('projects/' + p.id + '/retry', {})
                  })
                }
              >
                Opnieuw controleren
              </button>
            )}
          </Note>
        </div>
      )}
      <Tabs
        value={tab}
        set={(next) => {
          if (next === 'preview' && tab !== 'preview') selectVersion(previews[0]?.id || '')
          setTab(next)
        }}
        items={{
          werk: 'Werkruimte',
          taken: 'Taakbord',
          gesprek: 'Gesprek',
          bron: 'Broncode',
          git: 'Git',
          preview: 'Preview',
          bewijs: 'Uitgaven',
          terminal: 'Terminal',
          log: 'Activiteit',
        }}
      />
      {tab === 'taken' && <Board key={p.id} w={w} goals={goals} terug={() => setTab('werk')} />}
      {tab === 'werk' && (
        <div className="cols">
          <div className="stack large">
            {w.owner && <Composer key={p.id} p={p} w={w} pending={active} last={goals[0]} />}
            {goals.map((g) => (
              <Pipeline key={g.id} g={g} w={w} review={() => plan(g)} />
            ))}
          </div>
          <div className="stack large">
            <Panel title="Projectomgeving">
              <div className="facts">
                <div>
                  <span>
                    <GitBranch size={16} />
                    Bronbeheer
                  </span>
                  <b>{w.state.forgejo ? 'Forgejo' : 'Lokale Git'}</b>
                </div>
                <div>
                  <span>
                    <Box size={16} />
                    Bouwrecept
                  </span>
                  <b>{p.target === 'web' ? 'Statisch web' : 'Niet actief'}</b>
                </div>
                <div>
                  <span>
                    <Server size={16} />
                    Runners
                  </span>
                  <b>{can}</b>
                </div>
                <div>
                  <span>
                    <ShieldCheck size={16} />
                    Netwerk
                  </span>
                  <b>Offline recept</b>
                </div>
              </div>
              <p className="fine inset">
                De worker haalt taken op via de beheer-API. Het webrecept zelf werkt offline.
              </p>
              {w.owner && (
                <div className="panelFoot">
                  {can ? (
                    <More w={w} to="runners" text="Runners beheren" />
                  ) : (
                    <button className="link" onClick={() => w.open('runner', p.id)}>
                      <Plus size={15} />
                      Runner maken
                    </button>
                  )}
                </div>
              )}
            </Panel>
            <Panel title="Recente activiteit">
              <Timeline log={w.events.filter((e) => e.project === p.id).slice(0, 5)} w={w} />
            </Panel>
          </div>
        </div>
      )}
      {tab === 'terminal' && (
        <Terminal key={p.id} w={w} p={p} goal={goals[0]} proof={previews.find((g) => g.sha === p.sha)} />
      )}
      {tab === 'gesprek' && <Conversation key={p.id} p={p} w={w} />}
      {tab === 'git' && <Repository key={p.id} p={p} w={w} />}
      {tab === 'bron' && <Sources key={p.id} p={p} w={w} />}
      {tab === 'preview' &&
        (preview ? (
          <>
            <Preview g={preview} versions={previews} select={selectVersion} />
            <div className="afterPreview">
              <Pipeline
                key={preview.id}
                g={preview}
                w={w}
                inPreview
                review={() => {
                  setTab('werk')
                  window.scrollTo(0, 0)
                }}
              />
            </div>
          </>
        ) : (
          <Panel>
            <Empty title="Geen getoetste preview" icon={MonitorPlay}>
              Na de technische controle en de onafhankelijke regelcontrole verschijnt hier het webpakket.
            </Empty>
          </Panel>
        ))}
      {tab === 'bewijs' && <ReleaseList w={w} project={p.id} />}
      {tab === 'log' && (
        <Panel>
          <Timeline log={w.events.filter((e) => e.project === p.id)} w={w} full />
        </Panel>
      )}
    </>
  )
}
export function Builds({ w }: Props) {
  const s = w.state.studio
  const [project, set] = useState('')
  const list = Object.values(s.goals)
    .sort(byDate)
    .filter((g) => g.plan?.length && (!project || g.project === project))
  return (
    <>
      <Header
        title="Bouw en test"
        sub="Bouw, technische verificatie en regelcontrole per opdracht."
        action={
          <select aria-label="Filter project" value={project} onChange={(e) => set(e.target.value)}>
            <option value="">Alle projecten</option>
            {Object.values(s.projects).map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </select>
        }
      />
      <div className="stack large">
        {list.length ? (
          list.map((g) => (
            <Panel key={g.id} title={s.projects[g.project].name} action={<Commit sha={g.sha} />}>
              <div className="jobGroup">
                {(g.plan ?? []).slice(2).map((j) => (
                  <JobDetail key={j} j={s.jobs[j]} />
                ))}
              </div>
              <div className="panelFoot pair">
                <span>{fmt(g.created)}</span>
                <button className="link" onClick={() => w.go('project', g.project)}>
                  Open project <ArrowRight size={14} />
                </button>
              </div>
            </Panel>
          ))
        ) : (
          <Panel>
            <Empty title="Nog geen bouwtaken" icon={Box}>
              Taken verschijnen zodra je een opdracht plant.
            </Empty>
          </Panel>
        )}
        <Note>
          Een regelcontrole verifieert de inhoud van het pakket en de herbouw. Voor gebruik buiten het lab
          blijft onafhankelijke functionele validatie nodig.
        </Note>
      </div>
    </>
  )
}
function ReleaseList({ w, project }: { w: Work; project?: string }) {
  const s = w.state.studio
  const selected = !project && w.page === 'uitgaven' ? w.selection : ''
  // Laat bij een nog niet ververste toestand nooit een ander pakket vooraan
  // verschijnen. Een gedeelde URL opent steeds de aangeduide uitgave.
  if (selected && !Object.hasOwn(s.releases, selected))
    return (
      <Panel>
        <Empty
          icon={Archive}
          title="Uitgave nog niet beschikbaar"
          action={
            <div className="actions">
              <button onClick={() => w.refresh()}>Opnieuw ophalen</button>
              <button onClick={() => w.go('uitgaven')}>Alle uitgaven</button>
            </div>
          }
        >
          De gekozen versie is nog niet opgehaald of valt buiten je toegang.
        </Empty>
      </Panel>
    )
  const list = Object.values(s.releases)
    .sort((a, b) => Number(b.id === selected) - Number(a.id === selected) || byDate(a, b))
    .filter((r) => !project || r.project === project)
  if (!list.length)
    return (
      <Panel>
        <Empty title="Nog geen uitgaven" icon={Archive}>
          Na de tests en je akkoord verschijnen hier de pakketten met hun bewijs.
        </Empty>
      </Panel>
    )
  return (
    <div className="stack large">
      {list.map((r) => (
        <Panel key={r.id} className="release">
          <div className="releaseHead">
            <Glyph name={s.projects[r.project].name} />
            <div>
              <h2>{s.projects[r.project].name}</h2>
              <div className="meta">
                <code>{r.version}</code>
                {selected === r.id && <strong>Geselecteerde uitgave</strong>}
                <span>{fmt(r.created)}</span>
                <Commit sha={r.sha} />
              </div>
            </div>
            <Badge state="EXPERIMENTAL" />
          </div>
          {r.forge_status && r.forge_status !== 'LOCAL' && (
            <div className="meta">
              <span>Forgejo</span>
              <Badge state={r.forge_status} />
              {r.forge_id && <span>Tag en alle drie bestanden teruggelezen</span>}
              {r.forge_status === 'BLOCKED' && w.owner && (
                <button
                  className="link"
                  onClick={() =>
                    w.act(() => api(`releases/${r.id}/retry`, {}), 'Kopie opnieuw aangevraagd')
                  }
                >
                  Kopie opnieuw controleren
                </button>
              )}
            </div>
          )}
          <div className="digest">
            <span>SHA-256</span>
            <code>{r.digest}</code>
            <CopyText text={r.digest} />
          </div>
          <div className="actions">
            <a className="button primary" href={href(r.artifact)}>
              <FileArchive size={16} />
              Webpakket
            </a>
            <a className="button" href={href(r.sbom)}>
              <Layers3 size={16} />
              SBOM
            </a>
            <a className="button" href={href(r.evidence)}>
              <FileCheck2 size={16} />
              Uitgiftebewijs
            </a>
            <button className="link" onClick={() => w.go('project', r.project)}>
              Open project
              <ArrowRight size={15} />
            </button>
          </div>
          {r.image && (
            <details className="imageKit">
              <summary>
                <ChevronRight size={14} />
                Linux-image · amd64
              </summary>
              <p>
                Deze uitgave kan lokaal in een apart lab worden geladen. Een test op het doelplatform blijft
                nodig.
              </p>
              <div className="digest">
                <span>Manifest</span>
                <code>{r.image.digest}</code>
                <CopyText text={r.image.digest} label="Kopieer manifestdigest" />
              </div>
              <div className="digest">
                <span>Archief</span>
                <code>{r.image.archive_sha256}</code>
                <CopyText text={r.image.archive_sha256} label="Kopieer archiefhash" />
              </div>
              <div className="actions">
                {['image', 'image-sbom', 'image-manual'].map((path, i) => (
                  <a key={path} className="button" href={'/v1/releases/' + r.id + '/' + path}>
                    <Download size={15} />
                    {['OCI-archief', 'Softwarelijst image', 'Installatiekaart'][i]}
                  </a>
                ))}
              </div>
              {r.install_profile && (
                <Installation key={r.id} id={r.id} image={r.image} profile={r.install_profile} />
              )}
            </details>
          )}
          <Signature w={w} r={r} />
          <StageActions w={w} r={r} />
        </Panel>
      ))}
    </div>
  )
}
export function Releases({ w }: Props) {
  return (
    <>
      <Header title="Uitgaven" sub="Goedgekeurde proefpakketten met een vaste commit en SHA-256." />
      <ReleaseList w={w} />
    </>
  )
}
