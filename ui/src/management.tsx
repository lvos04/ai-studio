import { PlatformSettings } from './integrations'
import { UsagePanel } from './usage'
import { CapacityPanel } from './capacity'
import { RuntimeChecks } from './runtimes'
import { StageDecision } from './staging'
import { useEffect, useState, type FormEvent } from 'react'
import {
  Download,
  ChevronRight,
  ArrowRight,
  Box,
  FileUp,
  FolderPlus,
  LayoutList,
  KeyRound,
  Link2,
  Pause,
  Play,
  Plus,
  RefreshCw,
  Server,
  ShieldCheck,
  Unplug,
  UserRoundPlus,
} from 'lucide-react'
import { api, fmt, label, programName, type Actor, type Dialog, type Runner, type Work } from './model'
import { Badge, Commit, CopyText, Empty, Header, Modal, Note, Panel, Submit } from './common'
type Props = { w: Work }
type FormProps = Props & { close: () => void; error: string; id: string }
function Options({ w }: { w: Work }) {
  return (
    <>
      {Object.values(w.state.studio.projects).map((p) => (
        <option key={p.id} value={p.id}>
          {p.name}
        </option>
      ))}
    </>
  )
}
async function archive(file: File) {
  if (file.size > 2 * 1024 * 1024) throw Error('Kies een ZIP van maximaal 2 MiB.')
  const bytes = new Uint8Array(await file.arrayBuffer())
  let str = ''
  for (let i = 0; i < bytes.length; i += 16384) str += String.fromCharCode(...bytes.subarray(i, i + 16384))
  return btoa(str)
}
function ErrorText({ error }: { error: string }) {
  return error ? (
    <div role="alert" className="error">
      {error}
    </div>
  ) : null
}
function New({ w, close, error }: FormProps) {
  const [mode, setMode] = useState('nieuw'),
    [target, setTarget] = useState('web'),
    [file, setFile] = useState<File | null>(null)
  const [template, setTemplate] = useState(w.state.starters[0].id)
  const preset = w.state.starters.find((s) => s.id === template)!
  const options = (w.state.imports ?? []).filter((s) => !s.disabled)
  const [selected, choose] = useState(options[0]?.id || ''),
    [commit, setCommit] = useState(''),
    [problem, setProblem] = useState(''),
    [checking, setChecking] = useState(false)
  const inspect = async () => {
    setChecking(true)
    setProblem('')
    setCommit('')
    try {
      const c = await api('imports/' + selected + '/check')
      if (c.id === selected) setCommit(c.commit)
    } catch (e) {
      setProblem(e instanceof Error ? e.message : 'Geen leesrecht.')
    } finally {
      setChecking(false)
    }
  }
  async function send(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    let project = ''
    const created = await w.act(async () => {
      const p = await api('projects/import', {
        name: data.get('name'),
        target,
        confirm: true,
        starter: mode === 'voorbeeld' ? template : undefined,
        source_id: mode === 'repository' ? selected : undefined,
        commit: mode === 'repository' ? commit : undefined,
        archive: mode === 'zip' && file ? await archive(file) : undefined,
      })
      project = p.id
    }, 'Project aangemaakt')
    if (created) {
      close()
      w.go('project', project)
    }
  }
  return (
    <Modal title="Nieuw project" close={close} subtitle="Begin met een eigen repository in de werkplaats.">
      <form className="stack" onSubmit={send}>
        <div className="seg projectMode">
          <button type="button" aria-pressed={mode === 'nieuw'} onClick={() => setMode('nieuw')}>
            <FolderPlus size={17} />
            Leeg project
          </button>
          <button
            type="button"
            aria-pressed={mode === 'voorbeeld'}
            onClick={() => {
              setMode('voorbeeld')
              setTarget('web')
            }}
          >
            <LayoutList size={17} />
            Sjabloon
          </button>
          <button type="button" aria-pressed={mode === 'zip'} onClick={() => setMode('zip')}>
            <FileUp size={17} />
            ZIP importeren
          </button>
          {options.length > 0 && (
            <button
              type="button"
              aria-pressed={mode === 'repository'}
              onClick={() => setMode('repository')}
            >
              <Link2 size={16} />
              Repository
            </button>
          )}
        </div>
        <label>
          Projectnaam
          <input autoFocus name="name" required maxLength={70} placeholder="Bijvoorbeeld Mijn takenlijst" />
        </label>
        {mode === 'voorbeeld' && (
          <>
            <label>
              Projectsjabloon
              <select value={template} onChange={(e) => setTemplate(e.target.value)}>
                {w.state.starters.map((v) => (
                  <option value={v.id} key={v.id}>
                    {v.name} · v{v.version}
                  </option>
                ))}
              </select>
            </label>
            <div className="formPreview">
              <b>{preset.goal}</b>
              <p>{preset.fields.map((f) => f.label).join(' · ')}</p>
              <small>
                Na het aanmaken kun je de velden wijzigen. Webapp met een lichte Linux-runner. Alleen
                proefgebruik, geen vastgestelde verspreidingslicentie.
              </small>
            </div>
          </>
        )}
        {mode === 'repository' && (
          <>
            <label>
              Ingestelde bron
              <select
                name="bron"
                disabled={checking}
                value={selected}
                onChange={(e) => {
                  choose(e.target.value)
                  setProblem('')
                  setCommit('')
                }}
              >
                {options.map((x) => (
                  <option value={x.id} key={x.id}>
                    {x.name} · {x.kind}
                  </option>
                ))}
              </select>
            </label>
            <div className="pair">
              <button type="button" onClick={() => void inspect()} disabled={checking}>
                {checking ? 'Controleren…' : 'Bron controleren'}
              </button>
              {commit && (
                <span className="meta">
                  main <Commit sha={commit} />
                </span>
              )}
            </div>
            <small>
              Eenmalige kopie van tekstbestanden zonder Git-geschiedenis. Wijzigingen gaan alleen naar je
              nieuwe project.
            </small>
            <ErrorText error={problem} />
          </>
        )}
        {mode === 'zip' && (
          <label>
            Bronarchief
            <input
              type="file"
              accept=".zip"
              required
              onChange={(e) => setFile(e.target.files?.[0] ?? null)}
            />
            <small>
              Maximaal 2 MiB, 128 UTF-8-bestanden. Zet index.html in de hoofdmap voor een webpreview.
            </small>
          </label>
        )}
        <label>
          Doelplatform
          <select
            disabled={mode === 'voorbeeld'}
            value={target}
            onChange={(e) => setTarget(e.target.value)}
          >
            {w.state.targets.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name}
                {t.id === 'web' ? '' : ' · alleen bronbeheer'}
              </option>
            ))}
          </select>
        </label>
        <Note kind={target === 'web' ? 'info' : 'warn'}>
          {w.state.targets.find((t) => t.id === target)?.reason}
        </Note>
        <label className="tick">
          <input type="checkbox" required />
          <span>Ik bevestig dit projecttype en de bijbehorende testvoorwaarden.</span>
        </label>
        <ErrorText error={error} />
        <Submit
          busy={w.busy}
          disabled={
            mode === 'repository' && (!commit || !options.some((x) => x.id === selected) || checking)
          }
        >
          Project maken <ArrowRight size={16} />
        </Submit>
      </form>
    </Modal>
  )
}
function Invite({ w, close, error, id }: FormProps) {
  const [result, setResult] = useState<{
    id: string
    code: string
    expires: string
    role: string
    program: string
  } | null>(null)
  const [role, setRole] = useState('ci'),
    [program, setProgram] = useState('')
  const profiles = Object.values(w.state.local_programs || {})
  const kit = w.state.worker_kit
  async function send(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = Object.fromEntries(new FormData(e.currentTarget))
    await w.act(async () => {
      const r = await api<{ id: string; code: string; expires: string }>('workers/invite', data)
      setResult({ ...r, role, program })
    })
  }
  return (
    <Modal
      title="Worker koppelen"
      close={close}
      subtitle="Een worker haalt uitsluitend werk voor de gekozen rol op."
    >
      {result ? (
        <div className="stack">
          <Note kind="warn">
            De code is één keer bruikbaar tot {fmt(result.expires)}. Deel hem alleen met de bedoelde worker.
          </Note>
          <div className="digest">
            <code>{result.code}</code>
            <CopyText text={result.code} label="Kopieer koppelcode" />
          </div>
          {kit && !result.program ? (
            <>
              <a className="button primary" href={`/v1/workers/${result.id}/package`} download>
                <Download size={16} /> Download Linux-worker
              </a>
              <div>
                <h3>Start op Linux x86-64</h3>
                <p>
                  Pak de ZIP uit als gewone gebruiker in een lege map met rechten 0700. Controleer het
                  certificaat via een tweede kanaal. Start in deze map en voer de code in als erom wordt
                  gevraagd.
                </p>
              </div>
              <pre className="command">sha256sum -c SHA256SUMS{'\n'}bash koppel.sh</pre>
              <details>
                <summary>Vingerafdrukken controleren</summary>
                <p>TLS-certificaat · SHA-256</p>
                <pre data-testid="cert-hash" className="command">
                  {kit.certificate_sha256}
                </pre>
                <p>lds-worker · SHA-256</p>
                <pre data-testid="worker-hash" className="command">
                  {kit.worker_sha256}
                </pre>
              </details>
            </>
          ) : null}
          <details open={!!result.program || !kit}>
            <summary>Handmatig starten</summary>
            <p>
              Controleer het certificaat via een tweede kanaal. Bewaar de code op de geïsoleerde worker in
              het afgeschermde bestand koppelcode met rechten 0600.
            </p>
            <pre className="command">
              {result.program ? (
                <>
                  python3 scripts/ontwerper.py werk --programma {result.program} --rol {result.role} --url{' '}
                  {location.origin} --ca tls.crt --identiteit identiteit --code koppelcode
                </>
              ) : (
                <>
                  lds-worker -role {result.role} -url {location.origin} -ca tls.crt -state identiteit
                  -code-file koppelcode -invitation {result.id}
                </>
              )}
            </pre>
          </details>
          <button className="primary" onClick={close}>
            Sluiten
          </button>
        </div>
      ) : (
        <form className="stack" onSubmit={send}>
          <label>
            Naam van de worker
            <input autoFocus name="name" required maxLength={50} placeholder="Bijvoorbeeld Bouw 01" />
          </label>
          <label>
            Rol
            <select
              name="role"
              value={role}
              onChange={(e) => {
                setRole(e.target.value)
                setProgram('')
              }}
            >
              <option value="ci">Bouw en verificatie</option>
              <option value="maker">Ontwerp en implementatie</option>
              <option value="audit">Regelcontrole</option>
            </select>
          </label>
          {role !== 'ci' && profiles.length > 0 && (
            <label>
              Programma
              <select name="program" value={program} onChange={(e) => setProgram(e.target.value)}>
                <option value="">Standaardworker</option>
                {profiles.map((item) => (
                  <option key={item.id} value={item.id}>
                    {programName(item.id)} · {item.version} · offline
                  </option>
                ))}
              </select>
            </label>
          )}
          <label>
            Toegang
            <select key={program} required={!!program} name="project" defaultValue={id}>
              <option value="">{program ? 'Kies één webproject' : 'Alle eigen projecten'}</option>
              {program ? (
                Object.values(w.state.studio.projects)
                  .filter((p) => p.target === 'web' && p.source === 'nieuw')
                  .map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                    </option>
                  ))
              ) : (
                <Options w={w} />
              )}
            </select>
          </label>
          <Note>
            {program
              ? 'Deze worker krijgt per taak alleen de opdracht, eisen en eventueel een tekstvoorstel. Bereid het gekozen offlineprogramma voor volgens de providerhandleiding.'
              : 'Maak de koppeling op een voorbereide worker. De studio krijgt geen toegang tot hostbeheer.'}
          </Note>
          <ErrorText error={error} />
          <Submit busy={w.busy}>Eenmalige code maken</Submit>
        </form>
      )}
    </Modal>
  )
}
function RunnerForm({ w, close, error, id }: FormProps) {
  const s = w.state.studio
  const [pid, setPID] = useState(id || Object.keys(s.projects)[0] || '')
  const available = Object.values(s.nodes).filter(
    (n) => n.role === 'ci' && n.state === 'READY' && (!n.project || n.project === pid),
  )
  const [mode, setMode] = useState('warm')
  const [picked, setPicked] = useState('')
  const node = available.find((n) => n.id === picked) || available[0]
  const p = s.projects[pid]
  async function send(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    await w.act(async () => {
      await api('runners/provision', {
        project: pid,
        node: data.get('node'),
        native: !!node?.native,
        name: data.get('name'),
        profile: 'linux-docker-amd64',
        ephemeral: mode === 'ephemeral',
        cpu: Number(data.get('cpu')),
        memory: Number(data.get('memory')),
        confirm: true,
      })
      close()
    }, 'Runner ingepland. De worker bevestigt zo hoeveel ruimte er is.')
  }
  return (
    <Modal
      title="Nieuwe runner"
      subtitle="Reserveer één bouwtaak tegelijk op een gekoppelde worker."
      close={close}
    >
      {!p ? (
        <Empty
          title="Maak eerst een project"
          action={<button onClick={() => w.open('nieuw')}>Nieuw project</button>}
        />
      ) : (
        <form className="stack" onSubmit={send}>
          <label>
            Project
            <select value={pid} onChange={(e) => setPID(e.target.value)}>
              <Options w={w} />
            </select>
          </label>
          {p.target !== 'web' ? (
            <Note kind="warn">Voor dit platform is geen getoetst uitvoerprofiel beschikbaar.</Note>
          ) : !available.length ? (
            <>
              <Note kind="warn">
                Er is geen gekoppelde bouwwerker voor dit project. Maak eerst een koppeling met de rol Bouw.
              </Note>
              <button type="button" className="primary" onClick={() => w.open('worker', pid)}>
                Worker koppelen
              </button>
            </>
          ) : (
            <>
              <label>
                Naam
                <input
                  autoFocus
                  name="name"
                  required
                  defaultValue={'Linux ' + (Object.keys(s.runners).length + 1)}
                  maxLength={50}
                />
              </label>
              <label>
                Worker
                <select name="node" key={pid} value={node?.id} onChange={(e) => setPicked(e.target.value)}>
                  {available.map((n) => (
                    <option key={n.id} value={n.id}>
                      {n.name} · v{n.version}
                      {n.native ? ' · Forgejo ' + n.native : ''}
                    </option>
                  ))}
                </select>
              </label>
              {node?.native && (
                <Note>
                  Studio maakt een eenmalige Forgejo-registratie en een proefbranch. De runner voert alleen
                  het vaste controlerecept uit. Bij een fout blijft deze capaciteit geblokkeerd.
                </Note>
              )}
              <div className="twocol">
                <label>
                  vCPU
                  <input name="cpu" type="number" defaultValue={2} min={1} max={4} required />
                </label>
                <label>
                  Geheugen in MiB
                  <input name="memory" type="number" defaultValue={2048} min={512} max={8192} required />
                </label>
              </div>
              <label>
                Levensduur
                <select value={mode} onChange={(e) => setMode(e.target.value)}>
                  <option value="warm">Herbruikbaar binnen project</option>
                  <option value="ephemeral">Eenmalig voor één taak</option>
                </select>
              </label>
              <Note>
                Linux amd64 · Statisch web · Geen projectcommando’s. De waarden zijn planningsgrenzen. De VM
                moet de systeemlimieten afdwingen.
                {mode === 'ephemeral' && ' Verificatie heeft daarna een tweede runner nodig.'}
              </Note>
              <label className="tick">
                <input required type="checkbox" />
                <span>Ik geef deze worker toegang tot de bron van {p.name} voor dit recept.</span>
              </label>
              <ErrorText error={error} />
              <Submit busy={w.busy}>Runner aanmaken</Submit>
            </>
          )}
        </form>
      )}
    </Modal>
  )
}

function Review({ w, id, error, close }: FormProps) {
  const s = w.state.studio,
    ap = s.approvals[id],
    g = s.goals[ap?.goal]
  const [reason, setReason] = useState(''),
    [reject, setReject] = useState(false)
  if (ap?.stage) return <StageDecision w={w} ap={ap} close={close} error={error} />
  if (!g || !ap)
    return (
      <Modal title="Besluit niet beschikbaar" close={close}>
        <p>Controleer het logboek.</p>
      </Modal>
    )
  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    let selected = ''
    const ok = await w.act(
      async () => {
        if (ap.status === 'PENDING')
          await api('approvals/' + ap.id + '/decision', {
            approve: !reject,
            arguments_hash: ap.arguments_hash,
            reason,
          })
        if (!reject)
          selected = (await api('releases', { approval_id: ap.id, arguments_hash: ap.arguments_hash })).id
      },
      reject ? 'Uitgifte geweigerd' : 'Proefversie vrijgegeven',
    )
    if (ok) {
      close()
      w.go(reject ? 'akkoorden' : 'uitgaven', selected)
    }
  }
  return (
    <Modal
      title={reject ? 'Uitgifte weigeren' : 'Proefversie beoordelen'}
      close={close}
      subtitle={s.projects[ap.project].name}
    >
      <form className="stack" onSubmit={submit}>
        <div className="meta">
          <Commit sha={ap.target} />
          <span>Geldig tot {fmt(ap.expires)}</span>
        </div>
        <p>{ap.impact}</p>
        <div className="digest">
          <span>SHA-256</span>
          <code>{g.digest}</code>
        </div>
        {g.image && (
          <div className="digest">
            <span>OCI</span>
            <code>{g.image.digest}</code>
          </div>
        )}
        <div className="checkList">
          {g.require_review && (
            <div className="pair">
              <span>Functieproeven ({Object.keys(g.reviews ?? {}).length})</span>
              <Badge state="ACCEPTED" />
            </div>
          )}
          {g.browser && (
            <div className="pair">
              <span>
                Browserproef · {g.browser.screens.reduce((n, shot) => n + (shot.checks?.length || 0), 0)}{' '}
                controles op twee breedtes
              </span>
              <Badge state="PASS" />
            </div>
          )}
          {g.plan?.map((job) => (
            <div key={job} className="pair">
              <span>{s.jobs[job].label}</span>
              <Badge state={s.jobs[job].state} />
            </div>
          ))}
        </div>
        <Note kind="warn">
          De regelcontrole bewijst geen volledige functionele werking. Controleer de preview en je eigen
          eisen voordat je akkoord geeft.
        </Note>
        {ap.status === 'PENDING' && (
          <>
            <label>
              Reden
              <textarea
                name="reason"
                onChange={(e) => setReason(e.target.value)}
                value={reason}
                rows={2}
                required
                maxLength={250}
                placeholder="Leg je beoordeling vast…"
              />
            </label>
            {!reject && (
              <label className="tick">
                <input required type="checkbox" />
                <span>Ik heb de proefversie voor deze commit gecontroleerd.</span>
              </label>
            )}
          </>
        )}
        <ErrorText error={error} />
        <div className="actions end">
          {ap.status === 'PENDING' && (
            <button type="button" onClick={() => setReject(!reject)}>
              {reject ? 'Terug' : 'Weigeren'}
            </button>
          )}
          <Submit busy={w.busy} danger={reject} disabled={!['PENDING', 'APPROVED'].includes(ap.status)}>
            {reject ? 'Weigering bevestigen' : 'Proefversie vrijgeven'}
          </Submit>
        </div>
      </form>
    </Modal>
  )
}
function Stop({ w, error, close }: FormProps) {
  const stopped = w.state.studio.stopped
  return (
    <Modal title={stopped ? 'Planning hervatten' : 'Noodstop activeren'} close={close}>
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          const confirm = new FormData(e.currentTarget).get('confirm')
          void w.act(async () => {
            await api('emergency', { stop: !stopped, confirm })
            close()
          })
        }}
      >
        <Note kind="warn">
          {stopped
            ? 'Eerdere bevoegdheden blijven ingetrokken. Koppel workers opnieuw.'
            : 'Dit stopt alle open opdrachten en trekt alle workeridentiteiten en ongebruikte akkoorden in. Een offline worker kan doorwerken tot de lease verloopt. Git en bestaande uitgaven blijven bewaard.'}
        </Note>
        <label>
          Typ Studio ter bevestiging
          <input autoFocus name="confirm" pattern="Studio" required autoComplete="off" />
        </label>
        <ErrorText error={error} />
        <Submit busy={w.busy} danger={!stopped}>
          {stopped ? 'Planning hervatten' : 'Alles stoppen'}
        </Submit>
      </form>
    </Modal>
  )
}
function Reader({ w, error, close }: FormProps) {
  const [role, setRole] = useState('viewer')
  return (
    <Modal
      title="Projectlezer toevoegen"
      subtitle="Een lezer kan de bron en pakketten downloaden, zonder schrijfrechten."
      close={close}
    >
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          const body = Object.fromEntries(new FormData(e.currentTarget))
          void w.act(async () => {
            await api('accounts', { ...body, role })
            close()
          }, 'Projecttoegang toegevoegd')
        }}
      >
        <label>
          Project
          <select name="project" required>
            <Options w={w} />
          </select>
        </label>
        <label>
          Projectrol
          <select name="role" value={role} onChange={(e) => setRole(e.target.value)}>
            <option value="viewer">Lezer</option>
            <option value="reviewer">Beoordelaar</option>
          </select>
        </label>
        {role === 'reviewer' && (
          <small>
            Kan een functieproef vastleggen en uitgifte blokkeren. Alleen de beheerder kan vrijgeven.
          </small>
        )}
        <label>
          Gebruikersnaam
          <input required name="login" autoComplete="off" maxLength={40} />
        </label>
        <label>
          Wachtwoord
          <input name="password" type="password" minLength={14} required autoComplete="new-password" />
        </label>
        <ErrorText error={error} />
        <Submit busy={w.busy}>{role === 'viewer' ? 'Lezer aanmaken' : 'Beoordelaar aanmaken'}</Submit>
      </form>
    </Modal>
  )
}
function MFA({ w, error, close, refreshSession }: FormProps & { refreshSession: () => Promise<void> }) {
  const [setup, setSetup] = useState<{ challenge: string; seed: string } | null>(null)
  useEffect(() => {
    void w.act(async () => setSetup(await api('mfa/start', {})))
  }, [])
  return (
    <Modal title="Tweede factor activeren" close={close}>
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          const otp = new FormData(e.currentTarget).get('otp')
          void w.act(async () => {
            await api('mfa/confirm', { challenge: setup?.challenge, otp })
            await refreshSession()
            close()
          }, 'Tweede factor ingeschakeld')
        }}
      >
        <Note>
          Voer de eenmalig getoonde sleutel in je authenticator in. Gebruik 6 cijfers en 30 seconden. Bewaar
          een afzonderlijke herstelkopie.
        </Note>
        {setup && (
          <div className="digest">
            <code>{setup.seed}</code>
            <CopyText text={setup.seed} />
          </div>
        )}
        <label>
          Verificatiecode
          <input name="otp" required inputMode="numeric" pattern="[0-9]{6}" autoComplete="one-time-code" />
        </label>
        <ErrorText error={error} />
        <Submit busy={w.busy} disabled={!setup}>
          Activeren
        </Submit>
      </form>
    </Modal>
  )
}
export function Dialogs({
  w,
  dialog,
  close,
  error,
  refreshSession,
}: Props & {
  dialog: { name: Dialog; id: string }
  close: () => void
  error: string
  refreshSession: () => Promise<void>
}) {
  const Partial = {
    nieuw: New,
    runner: RunnerForm,
    worker: Invite,
    stop: Stop,
    lezer: Reader,
    controle: Review,
    mfa: MFA,
    profielen: ProfileDialog,
  }[dialog.name]
  return (
    <Partial
      key={dialog.name + dialog.id}
      w={w}
      close={close}
      id={dialog.id}
      error={error}
      refreshSession={refreshSession}
    />
  )
}
function ProfileDialog({ w, close }: FormProps) {
  return (
    <Modal title="Ondersteuning per platform" close={close}>
      <div className="stack">
        {w.state.targets.map((t) => (
          <div className="profile" key={t.id}>
            <div className="pair">
              <b>{t.name}</b>
              <Badge state={t.state} />
            </div>
            <p>{t.reason}</p>
            <small>{t.required.join(' · ')}</small>
            {w.state.examples?.some((x) => x.platform === t.id) && (
              <div className="samples">
                <strong>Proefbestanden</strong>
                <p>
                  {t.id === 'windows'
                    ? 'Mediaback-up met fictieve gegevens. Kies de losse EXE of het MSI-pakket met dezelfde EXE. Installatie, gebruik en verwijdering zijn getest in Wine. Uitvoering op Windows staat nog open.'
                    : 'Teller voor een lege testemulator. Installeer versie 1 en daarna versie 2 met dezelfde tijdelijke testhandtekening.'}
                </p>
                {w.state.examples
                  .filter((x) => x.platform === t.id)
                  .map((x) => (
                    <div key={x.id}>
                      <a href={'/v1/examples/' + x.id + '/download'} download={x.file}>
                        <Download size={15} />
                        {x.file}
                      </a>
                      <small> · {Math.ceil(x.size / 1024).toLocaleString('nl-NL')} KiB</small>
                      <code>SHA-256 {x.sha256}</code>
                    </div>
                  ))}
              </div>
            )}
          </div>
        ))}
      </div>
    </Modal>
  )
}

function revoke(w: Work, name: string, route: string, msg: string) {
  if (window.prompt(msg + ' Typ ' + name + ' ter bevestiging.') !== name) return
  void w.act(async () => {
    await api(route, route.endsWith('/action') ? { action: 'revoke', confirm: name } : { confirm: name })
  }, 'Toegang ingetrokken')
}
function WorkerUpgrade({ w, r }: Props & { r: Runner }) {
  const [picked, setPicked] = useState(''),
    [name, setName] = useState(''),
    [verified, setVerified] = useState(false)
  const kit = w.state.worker_kit,
    s = w.state.studio,
    old = s.nodes[r.node]
  if (
    !w.owner ||
    !kit ||
    !old ||
    old.native ||
    old.version === kit.worker_version ||
    r.native ||
    r.ephemeral ||
    r.state !== 'PAUSED' ||
    r.job
  )
    return null
  const reserved = (id: string) =>
    Object.values(s.runners).some(
      (other) => other.id !== r.id && other.node === id && other.state !== 'REVOKED',
    )
  const candidates = Object.values(s.nodes).filter(
    (n) =>
      n.role === 'ci' &&
      !n.native &&
      n.state === 'READY' &&
      n.project === r.project &&
      n.worker_sha256 === kit.worker_sha256 &&
      n.version === kit.worker_version &&
      !reserved(n.id),
  )
  const next = candidates.find((n) => n.id === picked)
  const canUpdate = !!next && verified && name === r.name && !reserved(old.id)
  async function send(e: FormEvent) {
    e.preventDefault()
    if (!canUpdate || !next || !kit) return
    await w.act(async () => {
      await api('runners/' + r.id + '/upgrade', {
        from: r.node,
        to: next.id,
        confirm: name,
        worker_sha256: kit.worker_sha256,
      })
    }, 'Oude worker ingetrokken. De nieuwe worker bevestigt de capaciteit.')
  }
  return (
    <details className="workerUpgrade">
      <summary>
        <ChevronRight size={14} />
        Worker bijwerken naar v{kit.worker_version}
      </summary>
      {reserved(old.id) ? (
        <Note kind="warn">
          De huidige worker heeft nog andere reserveringen. Gebruik een eigen worker voor deze wissel.
        </Note>
      ) : candidates.length === 0 ? (
        <div className="stack">
          <p>
            Koppel eerst een nieuwe worker met de rol Bouw, alleen voor {s.projects[r.project]?.name}.
            Gebruik het actuele pakket uit Studio.
          </p>
          <button onClick={() => w.open('worker', r.project)}>
            <Link2 size={15} />
            Opvolger koppelen
          </button>
        </div>
      ) : (
        <form onSubmit={send} className="stack">
          <p>
            De reservering en het gebruik blijven bewaard. De toegang van {old.name} (v{old.version})
            vervalt direct na bevestiging.
          </p>
          <label>
            Nieuwe projectworker
            <select
              required
              value={next?.id || ''}
              onChange={(e) => {
                setPicked(e.target.value)
                setName('')
                setVerified(false)
              }}
            >
              <option value="">Kies een gekoppelde worker</option>
              {candidates.map((n) => (
                <option key={n.id} value={n.id}>
                  {n.name} · v{n.version} · {n.id.slice(0, 8)}
                </option>
              ))}
            </select>
          </label>
          {next && (
            <>
              <div>
                <small>SHA-256 van het workerprogramma</small>
                <pre className="command">{kit.worker_sha256}</pre>
              </div>
              <label className="tick">
                <input type="checkbox" checked={verified} onChange={(e) => setVerified(e.target.checked)} />
                <span>Ik heb het programma op de nieuwe worker gecontroleerd.</span>
              </label>
              <label>
                Typ de runnernaam {r.name}
                <input
                  required
                  maxLength={60}
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  autoComplete="off"
                />
              </label>
              <Submit busy={w.busy} disabled={!canUpdate}>
                Bevestig wissel
              </Submit>
            </>
          )}
        </form>
      )}
    </details>
  )
}
function RunnerCard({ w, r }: Props & { r: Runner }) {
  const s = w.state.studio
  const action = (act: string) =>
    void w.act(async () => {
      await api('runners/' + r.id + '/action', { action: act })
    }, 'Runner bijgewerkt')
  return (
    <div className="resource">
      <div className="pair">
        <b>{r.name}</b>
        <Badge state={r.state} />
      </div>
      <div className="meta">
        <span>{s.projects[r.project]?.name}</span>
        <span>{r.ephemeral ? 'Eenmalig' : 'Herbruikbaar'}</span>
        <span>
          {r.cpu} vCPU · {r.memory} MiB
        </span>
        <span>
          {r.used} {r.used === 1 ? 'toewijzing' : 'toewijzingen'}
        </span>
      </div>
      <small>
        {r.profile} · {s.nodes[r.node]?.name} {s.nodes[r.node]?.version && '· v' + s.nodes[r.node].version}
      </small>
      {r.native && (
        <div className="meta">
          <span>Forgejo</span>
          <Badge state={r.probe || 'PENDING'} />
          {r.probe_run && <span>Proef #{r.probe_run}</span>}
          {r.probe_commit && <Commit sha={r.probe_commit} />}
          {r.cleaned && <span>Registratie opgeruimd</span>}
        </div>
      )}
      {r.reason && <p>{r.reason}</p>}
      <WorkerUpgrade key={r.node + ':' + r.state} w={w} r={r} />
      {w.owner && r.state !== 'REVOKED' && (
        <div className="actions">
          {r.state === 'PAUSED' ? (
            <button onClick={() => action('resume')}>
              <Play size={14} />
              Hervatten
            </button>
          ) : (
            <button
              disabled={r.state === 'DRAINING' || (r.native && r.probe !== 'SYNCED')}
              onClick={() => action('drain')}
            >
              <Pause size={14} />
              Laten leeglopen
            </button>
          )}
          <button
            disabled={!!r.job || (r.native && r.probe !== 'SYNCED')}
            onClick={() => action('restart')}
          >
            <RefreshCw size={14} />
            Opnieuw toetsen
          </button>
          <button
            className="stop"
            disabled={!!r.job}
            onClick={() =>
              revoke(w, r.name, 'runners/' + r.id + '/action', 'Hiermee vervalt de runnerregistratie.')
            }
          >
            <Unplug size={15} />
            Intrekken
          </button>
        </div>
      )}
    </div>
  )
}
export function Runners({ w }: Props) {
  const s = w.state.studio,
    rs = Object.values(s.runners).sort((a, b) => b.created.localeCompare(a.created)),
    nodes = Object.values(s.nodes)
  return (
    <>
      <Header
        title="Runners"
        sub="Wijs een gekoppelde worker aan één project en bouwprofiel toe."
        action={
          w.owner ? (
            <>
              <button onClick={() => w.open('worker')}>
                <Link2 size={16} />
                Worker koppelen
              </button>
              <button className="primary" onClick={() => w.open('runner')}>
                <Plus size={16} />
                Nieuwe runner
              </button>
            </>
          ) : null
        }
      />
      <div className="cols">
        <div className="stack large">
          <Panel
            title={'Projectrunners · ' + rs.length}
            action={
              <button className="link" onClick={() => w.open('profielen')}>
                Platformen <ArrowRight size={14} />
              </button>
            }
          >
            {rs.length ? (
              rs.map((r) => <RunnerCard key={r.id} w={w} r={r} />)
            ) : (
              <Empty icon={Box} title="Geen projectrunner">
                Maak een runner voor een webproject. Voor de eerste stap is een gekoppelde bouwwerker nodig.
              </Empty>
            )}
          </Panel>
          <Note>
            De studio plant één zware bouwtaak tegelijk. Een herbruikbare runner kan zowel de bouw als de
            verificatie doen. Elke eenmalige runner krijgt één taak.
          </Note>
        </div>
        <Panel title={'Workers · ' + nodes.length}>
          {!nodes.length ? (
            <Empty icon={Server} title="Nog geen gekoppelde workers">
              Begin met de rollen Ontwerper, Bouw en Controleur.
            </Empty>
          ) : (
            nodes.map((n) => (
              <div key={n.id} className="resource">
                <div className="pair">
                  <b>{n.name}</b>
                  <Badge state={n.state} />
                </div>
                <small>
                  {label(n.role)}
                  {n.program &&
                    ' · ' + programName(n.program.id) + ' ' + n.program.version + ' offline'} ·{' '}
                  {n.project ? s.projects[n.project]?.name : 'Eigen projecten'}
                </small>
                <small>
                  Heartbeat {fmt(n.last_seen)}
                  {n.version && ' · v' + n.version}
                  {n.browser_contract && ' · Browserproef met Playwright'}
                </small>
                {w.owner &&
                  w.state.local_workers.includes(n.id) &&
                  (n.state === 'REVOKED' ? (
                    <>
                      <small>
                        De oude toegang blijft ingetrokken. De nieuwe worker krijgt dezelfde rol voor 24
                        uur.{n.role === 'ci' && ' Maak daarna je projectrunners opnieuw aan.'}
                      </small>
                      <button
                        disabled={s.stopped || w.busy}
                        onClick={() => {
                          const bericht =
                            'Koppel een nieuwe lokale worker voor dezelfde rol. Typ ' +
                            n.name +
                            ' ter bevestiging.'
                          if (window.prompt(bericht) !== n.name) return
                          void w.act(async () => {
                            await api('workers/' + n.id + '/replace-local', { confirm: n.name })
                          }, 'Nieuwe lokale worker gekoppeld. Controleer of de worker beschikbaar is.')
                        }}
                      >
                        <RefreshCw size={15} /> Lokale worker vervangen
                      </button>
                      {s.stopped && <small>Hervat eerst de planning.</small>}
                    </>
                  ) : (
                    <small>Lokale werkplaats · toegang tot {fmt(n.expires)}</small>
                  ))}
                {w.owner && n.state !== 'REVOKED' && (
                  <button
                    className="link redText"
                    onClick={() =>
                      revoke(
                        w,
                        n.name,
                        'workers/' + n.id + '/revoke',
                        'Deze worker en zijn runners verliezen toegang.',
                      )
                    }
                  >
                    <Unplug size={15} />
                    Koppeling intrekken
                  </button>
                )}
              </div>
            ))
          )}
        </Panel>
      </div>
    </>
  )
}
export function Approvals({ w }: Props) {
  const s = w.state.studio,
    list = Object.values(s.approvals).sort((a, b) => {
      const open = (status: string) => Number(['PENDING', 'APPROVED'].includes(status))
      return (
        open(b.status) - open(a.status) ||
        (open(a.status) ? a.expires.localeCompare(b.expires) : b.expires.localeCompare(a.expires))
      )
    })
  return (
    <>
      <Header title="Goedkeuringen" sub="Een besluit geldt eenmalig voor de vastgelegde versie." />
      <div className="stack large">
        {list.length ? (
          list.map((a) => (
            <Panel key={a.id} className="approval">
              <div className="pair">
                <h2>{s.projects[a.project].name}</h2>
                <Badge state={a.status} />
              </div>
              <span className="eyebrow">{a.stage ? 'Lokale testomgeving' : 'Proefuitgave'}</span>
              <p>{a.impact}</p>
              <div className="meta">
                <Commit sha={a.target} />
                <span>Geldig tot {fmt(a.expires)}</span>
              </div>
              {a.reason && <p>Besluit · {a.reason}</p>}
              <div className="actions">
                <button onClick={() => w.go('project', a.project)}>Bekijk project</button>
                {w.owner && ['PENDING', 'APPROVED'].includes(a.status) && (
                  <button className="primary" onClick={() => w.open('controle', a.id)}>
                    <ShieldCheck size={16} />
                    Beoordelen
                  </button>
                )}
              </div>
            </Panel>
          ))
        ) : (
          <Panel>
            <Empty icon={ShieldCheck} title="Geen besluiten nodig">
              Hier verschijnen aanvragen zodra een opdracht de technische controles heeft doorlopen.
            </Empty>
          </Panel>
        )}
      </div>
    </>
  )
}
export function Integrations({ w }: Props) {
  const h = w.health
  const records = [
    [
      'Forgejo',
      !w.state.forgejo ? 'LOCAL' : !h ? 'VERIFYING' : h.forgejo === 'BLOCKED' ? 'BLOCKED' : 'READY',
      !w.state.forgejo
        ? 'Deze installatie gebruikt uitsluitend lokale Git.'
        : 'Privérepositories, taakbranches en branchbescherming. ' +
          (h?.forgejo.includes('.') ? 'Versie ' + h.forgejo : ''),
    ],
    [
      'Lokale recepten',
      Object.values(w.state.studio.nodes).some(
        (n) => !n.program && n.role === 'maker' && n.state === 'READY',
      )
        ? 'READY'
        : 'OFFLINE',
      'Takenlijst, teller, informatiepagina of een eigen formulier. De ingebouwde recepten werken lokaal.',
    ],
    ['Multica', 'BLOCKED', 'Aanmelding en koppeling met een eigen server vereisen een aparte runtime.'],
    [
      'Externe provider-CLI’s',
      'BLOCKED',
      'Native aanmelding, quota, kosten en netwerkisolatie zijn niet bevestigd.',
    ],
    [
      'VM-beheer',
      'BLOCKED',
      'Gebruik een handmatig voorbereide en geïsoleerde worker. De studio heeft geen hostrechten.',
    ],
    [
      'Fysieke tests',
      'EXTERNAL_REQUIRED',
      'Afzonderlijk bewijs voor apparaten, TV en beeld- en geluidskwaliteit vereist.',
    ],
  ]
  return (
    <>
      <Header
        title="Integraties"
        sub="De status beschrijft deze installatie."
        action={
          <button onClick={() => w.open('profielen')}>
            Platformmatrix <ArrowRight size={15} />
          </button>
        }
      />
      {w.owner && <PlatformSettings />}
      <div className="grid">
        {records.map(([name, state, desc]) => (
          <Panel key={name} className="profile">
            <div className="pair">
              <h2>{name}</h2>
              <Badge state={state} />
            </div>
            <p>{desc}</p>
          </Panel>
        ))}
      </div>
      {w.owner && Object.values(w.state.local_programs || {}).length > 0 && (
        <div className="gapTop">
          <Panel title="Lokale tekstprogramma’s">
            {Object.values(w.state.local_programs || {}).map((program) => {
              const nodes = Object.values(w.state.studio.nodes).filter(
                (n) => n.program?.sha256 === program.sha256 && n.state === 'READY',
              )
              return (
                <div key={program.id} className="resource">
                  <div className="pair">
                    <b>
                      {programName(program.id)} {program.version}
                    </b>
                    <Badge state={nodes.length ? 'READY' : 'OFFLINE'} />
                  </div>
                  <small>
                    Toegestaan programma · <code>{program.sha256.slice(0, 12)}</code>
                  </small>
                  {nodes.map((n) => (
                    <small key={n.id}>
                      {label(n.role)} · {w.state.studio.projects[n.project || '']?.name} · {n.name}
                    </small>
                  ))}
                </div>
              )
            })}
            <p className="usage-help">
              Elke worker krijgt één rol in één webproject. De programma’s gebruiken een lokale rekendienst
              zonder extern account en kunnen dezelfde bron gebruiken.
            </p>
          </Panel>
        </div>
      )}
      {w.owner && <UsagePanel w={w} />}
      {w.owner && <RuntimeChecks w={w} />}
      <div className="gapTop">
        <Panel title="Taakgereedschap">
          <details className="catalog">
            <summary>Beschikbare MCP-functies ({w.state.tools.length})</summary>
            <p>
              Alleen tijdens een toegewezen taak. Iedere aanvraag gebruikt afgebakende rechten en een
              vervaldatum.
            </p>
            {w.state.tools.map((t) => (
              <div className="resource" key={t.name}>
                <h3>
                  <code>{t.name}</code>
                </h3>
                <p>{t.description}</p>
                <small>Vereist · {t.inputSchema.required.join(', ')}</small>
              </div>
            ))}
          </details>
        </Panel>
      </div>
      {w.owner && !!w.state.imports?.length && (
        <div className="gapTop">
          <Panel title="Bronkoppelingen">
            {w.state.imports.map((v) => (
              <div className="resource" key={v.id}>
                <div className="pair">
                  <h3>{v.name}</h3>
                  {v.disabled ? (
                    <Badge state="REVOKED" />
                  ) : (
                    <button
                      onClick={() =>
                        revoke(
                          w,
                          v.name,
                          'imports/' + v.id + '/revoke',
                          'Nieuwe imports via deze koppeling worden geblokkeerd. Lokale kopieën blijven staan. Trek ook het leesrecht bij de brondienst in.',
                        )
                      }
                    >
                      Import blokkeren
                    </button>
                  )}
                </div>
                <p>{v.kind} · alleen lezen · hoofdbranch main</p>
              </div>
            ))}
          </Panel>
        </div>
      )}
      <div className="gapTop">
        <Note>
          De limiet voor betaalde aanvragen is nul. Onbekende externe kosten blokkeren een aanvraag. Native
          aanmeldgegevens horen uitsluitend op de afzonderlijke runtime.
        </Note>
      </div>
    </>
  )
}
export function Preferences({ w }: Props) {
  const [users, setUsers] = useState<Actor[]>([])
  const h = w.health
  const [accountsError, setAccountsError] = useState(false)
  const [attempt, retry] = useState(0)
  useEffect(() => {
    if (!w.owner || w.busy) return
    const controller = new AbortController()
    const { signal } = controller
    void api<Actor[]>('accounts', undefined, signal)
      .then((accounts) => {
        if (!signal.aborted) {
          setUsers(accounts)
          setAccountsError(false)
        }
      })
      .catch(() => {
        if (!signal.aborted) {
          setUsers([])
          setAccountsError(true)
        }
      })
    return () => controller.abort()
  }, [w.busy, w.owner, attempt])
  return (
    <>
      <Header title="Instellingen" sub="Lokale toegang, versiegegevens en opslag." />
      <div className="cols">
        <div className="stack large">
          <Panel title="Mijn account">
            <div className="facts">
              <div>
                <span>Gebruikersnaam</span>
                <b>{w.user.name}</b>
              </div>
              <div>
                <span>Rol</span>
                <b>{label(w.user.role)}</b>
              </div>
              <div>
                <span>Tweede factor</span>
                <b>{w.user.mfa ? 'Actief' : w.state.mfa_available ? 'Uit' : 'Sleutel ontbreekt'}</b>
              </div>
            </div>
            {!w.user.mfa && w.state.mfa_available && (
              <div className="panelFoot">
                <button onClick={() => w.open('mfa')}>
                  <KeyRound size={15} />
                  Tweede factor activeren
                </button>
              </div>
            )}
          </Panel>
          {w.owner && (
            <Panel
              title="Projecttoegang"
              action={
                <button
                  className="link"
                  disabled={!Object.keys(w.state.studio.projects).length}
                  onClick={() => w.open('lezer')}
                >
                  <UserRoundPlus size={15} />
                  Lezer toevoegen
                </button>
              }
            >
              {accountsError && (
                <Note kind="warn">
                  <p role="alert">De lijst met projectrechten is niet beschikbaar.</p>
                  <button className="link" onClick={() => retry((n) => n + 1)}>
                    Projecttoegang opnieuw ophalen
                  </button>
                </Note>
              )}
              {users.map((u) => (
                <div className="resource" key={u.id}>
                  <div className="pair">
                    <b>{u.name}</b>
                    {u.role !== 'owner' && (
                      <button
                        className="link redText"
                        onClick={() =>
                          revoke(
                            w,
                            u.name,
                            'accounts/' + u.id + '/revoke',
                            'Deze lezer kan de bron en uitgaven niet langer downloaden.',
                          )
                        }
                      >
                        Intrekken
                      </button>
                    )}
                  </div>
                  <small>
                    {label(u.role)} ·{' '}
                    {u.project ? w.state.studio.projects[u.project]?.name : 'Alle projecten'}
                  </small>
                </div>
              ))}
            </Panel>
          )}
        </div>
        <div className="stack large">
          <Panel title="Installatie">
            {w.owner && w.healthError && (
              <Note kind="warn">
                <p role="alert">De actuele systeemstatus is niet beschikbaar.</p>
                <button className="link" onClick={w.retryHealth}>
                  Systeemstatus opnieuw ophalen
                </button>
              </Note>
            )}
            <div className="facts">
              <div>
                <span>Studioversie</span>
                <b>{w.state.version}</b>
              </div>
              <div>
                <span>Tijdzone</span>
                <b>Europa / Amsterdam</b>
              </div>
              {h && (
                <>
                  <div>
                    <span>PostgreSQL</span>
                    <b>{h.postgres}</b>
                  </div>
                  <div>
                    <span>Databaseschema</span>
                    <b>{h.schema}</b>
                  </div>
                  <div>
                    <span>Bestandsopslag</span>
                    <b>{(h.storage / 1024).toLocaleString('nl-NL', { maximumFractionDigits: 1 })} KiB</b>
                  </div>
                  <div>
                    <span>Gebeurtenissen</span>
                    <b>{h.events}</b>
                  </div>
                  <div>
                    <span>Open synchronisaties</span>
                    <b>{h.pending}</b>
                  </div>
                </>
              )}
            </div>
          </Panel>
          {h?.capacity && <CapacityPanel sample={h.capacity} />}
          <Note>
            Back-ups en herstel gebeuren buiten de websessie. Gebruik het herstelprotocol van de installatie
            en controleer de hashes vóór hervatting.
          </Note>
        </div>
      </div>
    </>
  )
}
