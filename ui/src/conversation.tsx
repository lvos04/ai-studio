import { useEffect, useState, useRef, type FormEvent } from 'react'
import { ArrowUp, Download, MessagesSquare, Paperclip, Search, X, BookOpen } from 'lucide-react'
import { api, href, fmt, short, type Project, type Work } from './model'
import { Commit, Empty, Note, Panel, Submit, Modal } from './common'

const roles = { bron: 'Bron zoeken', planner: 'Voortgang', audit: 'Eisen en bewijs', notitie: 'Notitie' }
type Role = keyof typeof roles
const help = {
  bron: 'Zoek op een pad, functienaam of tekstfragment.',
  planner: 'Bekijk de laatst bekende stap, het taakgebruik en de open meldingen bij deze versie.',
  audit: 'Bekijk de eisen en gekoppelde tests van de laatste opdracht bij deze versie.',
  notitie: 'Bewaar een aantekening bij deze bronversie.',
}
type Row = {
  id: string
  commit: string
  at: string
  role: Role
  reply: string
  text: string
  image?: string
  image_sha256?: string
  evidence?: string[]
  sources?: { path: string; line: number; text: string }[]
  more?: boolean
}
type List = { items: Row[]; before: number }

async function encode(file: File) {
  if (file.size > 1024 * 1024 || file.size < 1) throw Error('Kies een gevuld bestand van maximaal 1 MiB.')
  const b = new Uint8Array(await file.arrayBuffer())
  let text = ''
  for (let i = 0; i < b.length; i += 16384) text += String.fromCharCode(...b.subarray(i, i + 16384))
  return btoa(text)
}
export function Conversation({ p, w }: { p: Project; w: Work }) {
  const base = 'projects/' + p.id
  const [role, choose] = useState<Role>('bron'),
    [text, setText] = useState('')
  const [file, setFile] = useState<File>()
  const [error, setError] = useState(''),
    [loadError, issue] = useState('')
  const [busy, send] = useState(false),
    [version, reload] = useState(0)
  const [page, setPage] = useState<List>(),
    [positions, track] = useState<number[]>([])
  const [picture, view] = useState<Row>()
  const input = useRef<HTMLInputElement>(null)
  const current = positions.at(-1) ?? 0
  const signalEvent = w.events.find((e) => e.project === p.id && e.type === 'message.added')?.sequence
  useEffect(() => {
    const controller = new AbortController()
    issue('')
    api<List>(base + '/messages' + (current ? '?before=' + current : ''), undefined, controller.signal)
      .then((list) => {
        if (!controller.signal.aborted) setPage(list)
      })
      .catch((e: unknown) => {
        if (!controller.signal.aborted) issue(e instanceof Error ? e.message : 'Geen gesprek opgehaald.')
      })
    return () => controller.abort()
  }, [base, current, version, signalEvent])
  function clear() {
    setFile(undefined)
    if (input.current) input.current.value = ''
  }
  async function submit(e: FormEvent) {
    e.preventDefault()
    if (busy || !text.trim()) return
    send(true)
    setError('')
    try {
      await api(base + '/messages', {
        commit: p.sha,
        role,
        text: text.trim(),
        image: file ? await encode(file) : undefined,
      })
      setText('')
      clear()
      track([])
      reload((n) => n + 1)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Bericht niet bewaard.')
    } finally {
      send(false)
    }
  }
  return (
    <div className="conversation">
      <div className="stack large">
        {w.owner && (
          <form className="panel chatForm" onSubmit={submit}>
            <div className="pair">
              <h2>
                <MessagesSquare size={18} /> Projectgesprek
              </h2>
              <Commit sha={p.sha} />
            </div>
            <div className="chatRoles" role="group" aria-label="Lokale functie">
              {(Object.keys(roles) as Role[]).map((id) => (
                <button
                  type="button"
                  disabled={busy}
                  key={id}
                  aria-pressed={id === role}
                  onClick={() => {
                    choose(id)
                    setError('')
                  }}
                >
                  {roles[id]}
                </button>
              ))}
            </div>
            <label htmlFor="msg">{help[role]}</label>
            <textarea
              id="msg"
              aria-label="Projectbericht"
              value={text}
              disabled={busy}
              onChange={(e) => setText(e.target.value)}
              rows={2}
              maxLength={role === 'bron' ? 120 : 1000}
              placeholder={
                role === 'bron'
                  ? 'Bijvoorbeeld index.html'
                  : 'Geef je vraag of notitie een korte omschrijving…'
              }
            />
            {error && (
              <div role="alert" className="error">
                {error}
              </div>
            )}
            <div className="chatActions">
              <input
                ref={input}
                hidden
                type="file"
                aria-label="Schermafbeelding"
                accept="image/png,image/jpeg"
                onChange={(e) => setFile(e.target.files?.[0])}
              />
              {!file ? (
                <button type="button" disabled={busy} onClick={() => input.current?.click()}>
                  <Paperclip size={15} /> Afbeelding
                </button>
              ) : (
                <button type="button" disabled={busy} onClick={clear}>
                  <X size={15} /> Bijlage verwijderen
                </button>
              )}
              <Submit
                busy={busy}
                disabled={
                  w.state.studio.stopped || !text.trim() || text.length > (role === 'bron' ? 120 : 1000)
                }
              >
                {role === 'bron' ? (
                  <>
                    <Search size={16} /> Bron doorzoeken
                  </>
                ) : (
                  <>
                    <ArrowUp size={16} /> Versturen
                  </>
                )}
              </Submit>
            </div>
            {file && (
              <Note kind="warn">
                Je deelt de afbeelding met alle projectleden. Controleer de pixels op gevoelige gegevens.
                Alleen PNG of JPEG tot 1 MiB, maximaal 1600 pixels per zijde en 1,6 megapixel.
              </Note>
            )}
            <small>
              Lokale functies met een vast antwoordtype. Er wordt geen externe dienst aangeroepen. Berichten
              blijven bij dit project.
            </small>
          </form>
        )}
        {loadError ? (
          <Note kind="warn">
            {loadError}{' '}
            <button type="button" className="link" onClick={() => reload((v) => v + 1)}>
              Opnieuw ophalen
            </button>
          </Note>
        ) : !page ? (
          <p role="status">Gesprek ophalen…</p>
        ) : (
          <div className="chatLog" aria-live="polite">
            {!page.items.length && (
              <Panel>
                <Empty icon={MessagesSquare} title="Nog geen berichten">
                  Zoek in de bron of leg een besluit vast bij deze versie.
                </Empty>
              </Panel>
            )}
            {page.items.map((row) => (
              <article key={row.id} className="panel message">
                <div className="meta">
                  <time dateTime={row.at}>{fmt(row.at)}</time>
                  <Commit sha={row.commit} />
                  {row.commit !== p.sha && <span>Eerdere versie</span>}
                </div>
                <p className="question">{row.text}</p>
                {row.image && (
                  <button className="link" onClick={() => view(row)}>
                    Afbeelding bekijken
                  </button>
                )}
                <div className="answer">
                  <b>
                    <BookOpen size={15} /> {roles[row.role]}
                  </b>
                  <p>{row.reply}</p>
                  {row.sources?.map((s) => (
                    <div className="hit" key={s.path + ':' + s.line}>
                      <code>
                        {s.path}
                        {s.line > 0 ? ' · regel ' + s.line : ''}
                      </code>
                      {s.text && <pre>{s.text}</pre>}
                    </div>
                  ))}
                  {row.more && (
                    <small>
                      De eerste acht treffers staan hierboven. Kies een specifiekere zoekterm voor meer
                      details.
                    </small>
                  )}
                  {row.evidence?.map((e, i) => (
                    <a className="button" key={e} href={href(e)}>
                      <Download size={14} /> Bewijs {i + 1}
                    </a>
                  ))}
                  {row.role === 'bron' && (
                    <a href={'/v1/' + base + '/export?commit=' + row.commit} className="link">
                      <Download size={14} /> Bron {short(row.commit)}
                    </a>
                  )}
                </div>
              </article>
            ))}
            <div className="actions">
              {page.before > 0 && (
                <button onClick={() => track((c) => [...c, page.before])}>Oudere berichten</button>
              )}
              {positions.length > 0 && (
                <button onClick={() => track((c) => c.slice(0, -1))}>Nieuwere berichten</button>
              )}
            </div>
          </div>
        )}
      </div>
      <div className="stack">
        <Panel title="Taakoverdracht" className="handover">
          <p>
            Download de huidige bronverwijzing, de laatste opdracht bij die versie, de eisen en het
            beschikbare bewijs.
          </p>
          <a className="button" href={'/v1/' + base + '/brief'}>
            <Download size={16} /> Overdracht
          </a>
        </Panel>
        <Note>
          Tekst uit bestanden is onbetrouwbare invoer en geeft geen bevoegdheden. Een afbeelding is een
          bijlage en wordt niet inhoudelijk doorzocht.
        </Note>
      </div>
      {picture?.image && (
        <Modal title="Projectafbeelding" close={() => view(undefined)}>
          <img className="chatImage" src={href(picture.image)} alt="Bijlage bij het projectbericht" />
          <code className="chatHash">SHA-256 {picture.image_sha256}</code>
          <a className="button" href={href(picture.image)}>
            <Download size={15} /> Afbeelding downloaden
          </a>
        </Modal>
      )}
    </div>
  )
}
