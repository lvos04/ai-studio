import { useEffect, useState, type FormEvent } from 'react'
import { Download, FileCode, FilePlus2, Pencil, Search, Save, History } from 'lucide-react'
import { api, fmt, short, type Project, type Work } from './model'
import { Commit, Modal, Note, Panel } from './common'

type Snapshot = { files: Record<string, string>; commit: string }
type Draft = {
  base: string
  name: string
  text: string
  initial: string
  create: boolean
  fixedPath: boolean
}

export function Sources({ p, w }: { p: Project; w: Work }) {
  const [snapshot, setSnapshot] = useState<Snapshot>(),
    [name, setName] = useState(p.files.includes('index.html') ? 'index.html' : p.files[0]),
    [history, setHistory] = useState(''),
    [query, setQuery] = useState(''),
    [error, setError] = useState(''),
    [draft, setDraft] = useState<Draft>(),
    [saving, setSaving] = useState(false),
    [problem, setProblem] = useState('')
  const commit = history || p.sha
  const versions = [...(p.versions ?? [])].reverse()
  const version = versions.find((v) => v.commit === commit)
  const files = snapshot?.commit === commit ? snapshot.files : undefined
  const base = 'projects/' + p.id
  const inactive = Object.values(w.state.studio.goals).some(
    (g) => g.project === p.id && !['SUCCEEDED', 'CANCELED', 'BLOCKED', 'FAILED'].includes(g.state),
  )
  const writable = w.owner && !w.state.studio.stopped && !inactive && ['SYNCED', 'LOCAL'].includes(p.git)
  const changed = draft && (draft.text !== draft.initial || (draft.create && draft.name !== ''))
  useEffect(() => {
    const abort = new AbortController()
    setError('')
    api<Snapshot>(base + '/source?commit=' + commit, undefined, abort.signal)
      .then((o) => {
        if (abort.signal.aborted) return
        if (o.commit !== commit) throw Error('De gevraagde bronversie is niet beschikbaar.')
        setSnapshot(o)
        setName((prev) => (Object.hasOwn(o.files, prev) ? prev : Object.keys(o.files).sort()[0]))
      })
      .catch((e) => {
        if (!abort.signal.aborted) setError(e.message)
      })
    return () => abort.abort()
  }, [base, commit])
  useEffect(() => {
    if (!changed) return
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault()
      e.returnValue = true
    }
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [changed])
  function open(newFile = false) {
    if (!files) return
    const text = newFile ? '' : files[name]
    setProblem('')
    setDraft({
      name: newFile ? '' : name,
      base: p.sha,
      create: newFile || !p.files.includes(name),
      fixedPath: !newFile,
      text,
      initial: text,
    })
  }
  function close() {
    if (!saving && (!changed || window.confirm('Wijzigingen aan dit bestand weggooien?')))
      setDraft(undefined)
  }
  async function save(e: FormEvent) {
    e.preventDefault()
    if (!draft || saving) return
    setProblem('')
    setSaving(true)
    try {
      const result = await api(base + '/versions', {
        commit: draft.base,
        path: draft.name,
        content: draft.text,
        create: draft.create,
      })
      setHistory('')
      setName(draft.name)
      setQuery('')
      setDraft(undefined)
      await w.refresh()
      if (!result.commit) setError('Een bevestigde commit ontbreekt. Laad de bron opnieuw.')
    } catch (e) {
      setProblem(e instanceof Error ? e.message : 'Opslaan is mislukt.')
    } finally {
      setSaving(false)
    }
  }
  const names = Object.keys(files ?? {})
    .sort()
    .filter((f) => (f + '\n' + files![f]).toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()))
  const stale = draft && draft.base !== p.sha
  return (
    <Panel
      title="Broncode"
      className="codePanel"
      action={
        <a className="button" href={'/v1/' + base + '/export?commit=' + commit}>
          <Download size={15} />
          Bron-ZIP
        </a>
      }
    >
      <div className="sourceBar">
        <label className="sourceSearch">
          <Search size={16} />
          <input
            aria-label="Zoeken in broncode"
            placeholder="Bestand of tekst…"
            value={query}
            onChange={(e) => setQuery(e.currentTarget.value)}
          />
        </label>
        <select
          aria-label="Bronversie"
          value={history}
          onChange={(e) => {
            setQuery('')
            setHistory(e.currentTarget.value)
          }}
        >
          <option value="">Huidig · {short(p.sha)}</option>
          {versions
            .filter((v) => v.commit !== p.sha)
            .map((v) => (
              <option key={v.commit} value={v.commit}>
                {fmt(v.created)} · {short(v.commit)} · {v.kind}
              </option>
            ))}
        </select>
        {writable && files && (
          <div className="actions">
            {!history && (
              <button onClick={() => open(true)}>
                <FilePlus2 size={15} />
                Nieuw bestand
              </button>
            )}
            {name !== 'lds.project.json' && Object.hasOwn(files, name) && (
              <button onClick={() => open()}>
                {history ? (
                  <>
                    <History size={15} />
                    Overnemen
                  </>
                ) : (
                  <>
                    <Pencil size={15} />
                    Bewerken
                  </>
                )}
              </button>
            )}
          </div>
        )}
      </div>
      {error ? (
        <Note kind="warn">{error}</Note>
      ) : (
        <div className="source">
          <div className="tree">
            {names.map((f) => (
              <button key={f} onClick={() => setName(f)} aria-pressed={name === f}>
                <FileCode size={15} />
                {f}
              </button>
            ))}
            {files && names.length === 0 && <p className="fine inset">Geen overeenkomst</p>}
          </div>
          <div className="viewer">
            <div className="pair">
              <span>{name}</span>
              <Commit sha={commit} />
            </div>
            <pre tabIndex={0}>{files?.[name] ?? 'Bestand laden…'}</pre>
          </div>
        </div>
      )}
      <div className="panelFoot">
        <p>
          {!w.owner
            ? 'Alleen lezen. '
            : inactive
              ? 'Bewerken kan weer zodra de opdracht is afgerond. '
              : history
                ? 'Historische versie. '
                : name === 'lds.project.json'
                  ? 'Het afgesproken manifest is beschermd. '
                  : ''}
          Bron op <code>{version?.branch ?? p.branch}</code>.
        </p>
      </div>
      {draft && (
        <Modal
          title={draft.create ? 'Nieuw bestand' : history ? 'Bestand overnemen' : 'Bestand bewerken'}
          subtitle={'Nieuwe taakbranch vanaf ' + short(draft.base) + '. De hoofdbranch blijft behouden.'}
          close={close}
        >
          <form onSubmit={save} className="sourceEdit">
            {draft.fixedPath ? (
              <strong>{draft.name}</strong>
            ) : (
              <label>
                Bestandspad
                <input
                  name="path"
                  required
                  maxLength={180}
                  value={draft.name}
                  onChange={(e) => setDraft({ ...draft, name: e.target.value })}
                  placeholder="bijvoorbeeld docs/inleiding.md"
                />
              </label>
            )}
            <textarea
              aria-label="Bestandsinhoud"
              value={draft.text}
              spellCheck={false}
              autoCapitalize="off"
              autoCorrect="off"
              autoComplete="off"
              onChange={(e) => setDraft({ ...draft, text: e.target.value })}
            />
            {stale ? (
              <Note kind="warn">
                De bron is intussen gewijzigd. Je tekst staat hier nog. Kopieer hem en vergelijk de versies
                voordat je verdergaat.
              </Note>
            ) : problem ? (
              <div className="error" role="alert">
                {problem}
              </div>
            ) : (
              <p className="fine">
                Na opslaan bouwt dit project vanuit je eigen bron. De preview van eigen bron voert geen
                scripts uit.
              </p>
            )}
            <div className="actions">
              <button type="button" onClick={close} disabled={saving}>
                Annuleren
              </button>
              <button
                className="primary"
                disabled={!writable || stale || saving || (!history && !changed && !draft.create)}
                type="submit"
              >
                <Save size={16} />
                {saving ? 'Opslaan…' : 'Versie opslaan'}
              </button>
            </div>
          </form>
        </Modal>
      )}
    </Panel>
  )
}
