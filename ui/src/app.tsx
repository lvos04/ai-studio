import { createRoot } from 'react-dom/client'
import { useCallback, useEffect, useRef, useState } from 'react'
import {
  Archive,
  ArrowRight,
  Blocks,
  BookOpenCheck,
  Box,
  CheckCircle2,
  ChevronRight,
  CircleStop,
  FolderGit2,
  LayoutGrid,
  LoaderCircle,
  LogOut,
  Menu,
  PanelLeft,
  Play,
  Radio,
  Search,
  Server,
  Settings,
  ShieldCheck,
  SquareTerminal,
  TriangleAlert,
  Workflow,
  X,
  type LucideIcon,
} from 'lucide-react'
import {
  api,
  ApiError,
  label,
  setUser,
  type Dialog,
  type Health,
  type Page,
  type Session,
  type State,
  type StudioEvent,
  type User,
  type Work,
} from './model'
import { Auth } from './auth'
import { Brand, Modal, focusLoop } from './common'
import { Home, Projects, Workspace, Goals, Builds, Releases, Logbook } from './workspace'
import { Dialogs, Approvals, Integrations, Preferences, Runners } from './management'
import './style.css'

const pages: Record<Page, [string, LucideIcon]> = {
  start: ['Overzicht', LayoutGrid],
  projecten: ['Projecten', FolderGit2],
  doelen: ['Opdrachten', Workflow],
  tests: ['Bouw en test', Box],
  uitgaven: ['Uitgaven', Archive],
  runners: ['Runners', Server],
  integraties: ['Integraties', Blocks],
  akkoorden: ['Goedkeuringen', ShieldCheck],
  logboek: ['Logboek', SquareTerminal],
  instellingen: ['Instellingen', Settings],
  project: ['Werkruimte', BookOpenCheck],
}
function parseHash() {
  const [name, id] = location.hash.slice(1).split('/')
  return { page: (Object.hasOwn(pages, name) ? name : 'start') as Page, id: id || '' }
}
function Loading() {
  return (
    <div className="loading">
      <LoaderCircle className="spin" size={23} /> Werkplaats openen…
    </div>
  )
}
function App() {
  const [session, setSession] = useState<Session | null>(null),
    [error, setError] = useState('')
  const refresh = useCallback(async () => {
    try {
      const s = await api<Session>('session')
      setUser(s.user)
      setSession(s)
      setError('')
    } catch {
      setError('Geen verbinding met de beheerlaag.')
    }
  }, [])
  useEffect(() => {
    void refresh()
  }, [refresh])
  if (!session)
    return error ? (
      <div className="loading">
        {error}
        <button onClick={refresh}>Opnieuw verbinden</button>
      </div>
    ) : (
      <Loading />
    )
  return session.user ? (
    <Shell user={session.user} refreshSession={refresh} />
  ) : (
    <Auth session={session} refresh={refresh} />
  )
}
function Shell({ user, refreshSession }: { user: User; refreshSession: () => Promise<void> }) {
  const [route, setRoute] = useState(parseHash),
    [state, setState] = useState<State | null>(null),
    [events, setEvents] = useState<StudioEvent[]>([]),
    [health, setHealth] = useState<Health | null>(null),
    [healthError, setHealthError] = useState(false),
    [healthAttempt, retryHealth] = useState(0)
  const [dialog, setDialog] = useState<{ name: Dialog; id: string } | null>(null),
    [notice, setNotice] = useState<{ text: string; error: boolean } | null>(null),
    [busy, setBusy] = useState(false),
    [online, setOnline] = useState(true)
  const [menu, setMenu] = useState(false),
    [small, setSmall] = useState(false),
    [search, setSearch] = useState(false)
  const toggle = useRef<HTMLButtonElement>(null)
  const menuClose = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    if (!menu) return
    const desktop = window.matchMedia('(min-width:1001px)')
    const resize = () => {
      if (desktop.matches) setMenu(false)
    }
    menuClose.current?.focus()
    const previous = toggle.current
    desktop.addEventListener('change', resize)
    return () => {
      desktop.removeEventListener('change', resize)
      if (!desktop.matches) previous?.focus({ preventScroll: true })
    }
  }, [menu])
  const gate = useRef(false),
    owner = user.role === 'owner'
  const page = route.page
  const go = useCallback((page: Page, id?: string) => {
    location.hash = page + (id ? '/' + id : '')
    setMenu(false)
    setSearch(false)
    window.scrollTo(0, 0)
  }, [])
  useEffect(() => {
    function change() {
      setRoute(parseHash())
    }
    window.addEventListener('hashchange', change)
    return () => window.removeEventListener('hashchange', change)
  }, [])
  useEffect(() => {
    function key(e: KeyboardEvent) {
      if ((e.ctrlKey || e.metaKey) && e.key == 'k' && !document.querySelector('dialog[open]')) {
        e.preventDefault()
        setSearch(true)
      }
      if (e.key == 'Escape') setMenu(false)
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  }, [])
  const message = useCallback(
    (e: unknown) => {
      if (e instanceof ApiError && e.status === 401) {
        void refreshSession()
        return
      }
      setNotice({ error: true, text: e instanceof Error ? e.message : 'Onbekende fout' })
    },
    [refreshSession],
  )
  const refresh = useCallback(async () => {
    try {
      const next = await api<State>('state')
      setState((current) => (!current || current.revision <= next.revision ? next : current))
      setOnline(true)
    } catch (e) {
      if (e instanceof ApiError && e.status === 401) void refreshSession()
      else setOnline(false)
    }
  }, [refreshSession])
  useEffect(() => {
    let running = true
    let source: EventSource | undefined
    let timer = 0
    let connecting = false
    async function connect() {
      // Na een tijdelijke storing kan de eerste aanvraag of de stroom zelf
      // zijn gestopt. Laat de gewone herverbinding van EventSource met rust.
      if (!running || connecting || (source && source.readyState !== EventSource.CLOSED)) return
      connecting = true
      try {
        const initial = await api<StudioEvent[]>('events?recent=1')
        if (!running) return
        setEvents(initial)
        source = new EventSource('/v1/events?stream=1&cursor=' + (initial[0]?.sequence ?? 0))
        source.onmessage = (e) => {
          const item = JSON.parse(e.data) as StudioEvent
          setEvents((old) => [item, ...old.filter((i) => i.sequence !== item.sequence)].slice(0, 100))
          window.clearTimeout(timer)
          timer = window.setTimeout(() => void refresh(), 100)
        }
      } catch (e) {
        if (running) message(e)
      } finally {
        connecting = false
      }
    }
    void refresh().then(connect)
    const task = window.setInterval(() => {
      if (document.visibilityState === 'visible') void refresh().then(connect)
    }, 6000)
    return () => {
      running = false
      source?.close()
      clearInterval(task)
      window.clearTimeout(timer)
    }
  }, [refresh, message])
  useEffect(() => {
    if (!owner) return
    const controller = new AbortController()
    const { signal } = controller
    let timer = 0
    async function check() {
      try {
        const sample = await api<Health>('health', undefined, signal)
        if (!signal.aborted) {
          setHealth(sample)
          setHealthError(false)
        }
      } catch {
        if (!signal.aborted) {
          setHealth(null)
          setHealthError(true)
        }
      }
      if (!signal.aborted) timer = window.setTimeout(check, 20000)
    }
    void check()
    return () => {
      controller.abort()
      window.clearTimeout(timer)
    }
  }, [owner, healthAttempt])
  useEffect(() => {
    if (!notice || notice.error) return
    const t = setTimeout(() => setNotice(null), 4500)
    return () => clearTimeout(t)
  }, [notice])
  const act = async (fn: () => Promise<void>, success?: string) => {
    if (gate.current) return false
    gate.current = true
    setBusy(true)
    setNotice(null)
    try {
      await fn()
      await refresh()
      if (success) setNotice({ text: success, error: false })
      return true
    } catch (e) {
      message(e)
      return false
    } finally {
      gate.current = false
      setBusy(false)
    }
  }
  async function logout() {
    try {
      await api('logout', {})
      location.hash = ''
      await refreshSession()
    } catch (e) {
      message(e)
    }
  }
  if (!state)
    return online ? (
      <Loading />
    ) : (
      <div className="loading">
        Werkplaats onbereikbaar<button onClick={refresh}>Opnieuw proberen</button>
      </div>
    )
  const s = state.studio
  const open = (name: Dialog, id = '') => {
    setNotice(null)
    setDialog({ name, id })
  }
  const w: Work = {
    state,
    user,
    owner,
    events,
    health,
    healthError,
    retryHealth: () => retryHealth((n) => n + 1),
    selection: route.id,
    page,
    go,
    open,
    act,
    busy,
    refresh,
  }
  const pending = Object.values(s.approvals).filter((a) =>
    ['PENDING', 'APPROVED'].includes(a.status),
  ).length
  const nav = (ids: Page[]) =>
    ids.map((id) => {
      const [name, Icon] = pages[id]
      const selected = page === id || (page === 'project' && id === 'projecten')
      return (
        <a
          key={id}
          href={'#' + id}
          title={name}
          onClick={() => setMenu(false)}
          aria-current={selected ? 'page' : undefined}
        >
          <Icon size={18} />
          <span>{name}</span>
          {id === 'akkoorden' && pending > 0 && <b>{pending}</b>}
        </a>
      )
    })
  const contents = {
    start: Home,
    projecten: Projects,
    project: Workspace,
    doelen: Goals,
    tests: Builds,
    uitgaven: Releases,
    runners: Runners,
    integraties: Integrations,
    akkoorden: Approvals,
    logboek: Logbook,
    instellingen: Preferences,
  }[page]
  const Content = contents
  return (
    <div className={'shell ' + (menu ? 'mobileMenu ' : '') + (small ? 'slim' : '')}>
      {!menu && (
        <a
          className="skip"
          href="#inhoud"
          onClick={(e) => {
            e.preventDefault()
            document.getElementById('inhoud')?.focus()
          }}
        >
          Naar inhoud
        </a>
      )}
      {menu && <button className="scrim" aria-label="Menu sluiten" onClick={() => setMenu(false)} />}
      <div
        className="nav"
        id="zijmenu"
        role={menu ? 'dialog' : 'complementary'}
        aria-modal={menu || undefined}
        aria-label="Navigatie"
        onKeyDown={menu ? focusLoop : undefined}
      >
        <div className="brandRow">
          <Brand />
          <button
            ref={menuClose}
            className="icon mobile"
            aria-label="Sluiten"
            onClick={() => setMenu(false)}
          >
            <X size={20} />
          </button>
        </div>
        <div className="searchControl">
          <button
            className="find"
            aria-label="Zoeken"
            aria-keyshortcuts="Control+k Meta+k"
            onClick={() => setSearch(true)}
          >
            <Search size={16} />
            <span>Zoeken</span>
          </button>
          <kbd aria-hidden="true">Ctrl K</kbd>
        </div>
        <nav aria-label="Hoofdnavigatie">
          <small>WERKPLAATS</small>
          {nav(['start', 'projecten', 'doelen', 'tests', 'uitgaven'])}
          <small>BEHEER</small>
          {nav([
            ...(owner ? (['runners', 'integraties'] as Page[]) : []),
            'akkoorden',
            'logboek',
            'instellingen',
          ])}
        </nav>
        <div className="navBottom">
          <div className="infra">
            <span className={'led ' + (!online || s.stopped ? 'offline' : '')} />
            <div>
              <b>{s.stopped ? 'Noodstop actief' : online ? 'Studio online' : 'Verbinding weg'}</b>
              <small>Lokale versie {state.version}</small>
            </div>
          </div>
          <div className="identity">
            <span className="avatar">{user.name[0].toUpperCase()}</span>
            <div>
              <b>{user.name}</b>
              <small>{label(user.role)}</small>
            </div>
            <button className="icon" aria-label="Afmelden" title="Afmelden" onClick={logout}>
              <LogOut size={17} />
            </button>
          </div>
        </div>
      </div>
      <div className="body" inert={menu}>
        <header className="bar">
          <button
            ref={toggle}
            className="icon mobile"
            aria-label="Menu openen"
            aria-controls="zijmenu"
            aria-expanded={menu}
            onClick={() => setMenu(true)}
          >
            <Menu size={21} />
          </button>
          <button className="icon desktop" aria-label="Zijbalk wisselen" onClick={() => setSmall(!small)}>
            <PanelLeft size={18} />
          </button>
          <img src="/favicon.svg" width="28" height="28" alt="" />
          <div className="crumb">
            <span>Studio</span>
            <ChevronRight size={14} />
            <b>{pages[page][0]}</b>
          </div>
          <div className="spacer" />
          <div className="local">
            <Radio size={15} />
            {state.lab ? 'Lokaal testlab' : 'Experimenteel'}
          </div>
          {owner && (
            <button className={'stop ' + (s.stopped ? 'active' : '')} onClick={() => open('stop')}>
              {s.stopped ? <Play size={16} /> : <CircleStop size={16} />}
              {s.stopped ? 'Hervatten' : 'Noodstop'}
            </button>
          )}
        </header>
        {!online && (
          <div className="warning" role="alert">
            Geen verbinding. De getoonde gegevens kunnen verouderd zijn.
          </div>
        )}
        {s.stopped && (
          <div className="warning" role="alert">
            De noodstop is actief. Koppel workers opnieuw na het hervatten.
          </div>
        )}
        {s.pressure.mode !== 'NORMAL' && <div className="warning">{s.pressure.reason}</div>}
        <main className="content" id="inhoud" tabIndex={-1}>
          <Content key={page + route.id} w={w} />
        </main>
      </div>
      {dialog && (
        <Dialogs
          w={w}
          dialog={dialog}
          refreshSession={refreshSession}
          close={() => {
            setDialog(null)
            if (notice?.error) setNotice(null)
          }}
          error={notice?.error ? notice.text : ''}
        />
      )}
      {search && <Finder close={() => setSearch(false)} w={w} />}
      {notice && !dialog && (
        <div className={'toast ' + (notice.error ? 'bad' : '')} role={notice.error ? 'alert' : 'status'}>
          {notice.error ? <TriangleAlert size={18} /> : <CheckCircle2 size={18} />}
          <span>{notice.text}</span>
          <button aria-label="Melding sluiten" className="icon" onClick={() => setNotice(null)}>
            <X size={16} />
          </button>
        </div>
      )}
    </div>
  )
}
function Finder({ close, w }: { close: () => void; w: Work }) {
  const [q, setQ] = useState('')
  const items = [
    ...Object.values(w.state.studio.projects)
      .sort((a, b) => a.name.localeCompare(b.name))
      .map((p) => ({ name: p.name, page: 'project' as Page, id: p.id })),
    ...Object.entries(pages)
      .filter(([id]) => id != 'project' && (w.owner || !['runners', 'integraties'].includes(id)))
      .map(([k, v]) => ({ name: v[0], page: k as Page, id: '' })),
  ]
  const found = items.filter((i) => i.name.toLowerCase().includes(q.toLowerCase())).slice(0, 12)
  return (
    <Modal title="Zoeken" close={close}>
      <div className="stack">
        <input
          autoFocus
          aria-label="Zoek in projecten en schermen"
          value={q}
          placeholder="Project of scherm zoeken…"
          onChange={(e) => setQ(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.nativeEvent.isComposing && found[0]) {
              e.preventDefault()
              w.go(found[0].page, found[0].id)
            }
          }}
        />
        <div className="finder">
          {found.map((i) => (
            <button key={i.page + i.id} className="ghost" onClick={() => w.go(i.page, i.id)}>
              {i.name}
              <ArrowRight size={16} />
            </button>
          ))}
          {!found.length && <p>Geen resultaten</p>}
        </div>
      </div>
    </Modal>
  )
}
createRoot(document.getElementById('root')!).render(<App />)
