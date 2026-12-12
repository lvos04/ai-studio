import { useState } from 'react'
import { FileUp, Trash2, Terminal, ChevronRight } from 'lucide-react'
import { Badge, CopyText, Panel } from './common'
import { api, fmt, type Work, type RuntimeReport } from './model'

const captions: Record<string, string> = {
  headless: 'Niet-interactief',
  json: 'JSON',
  resume: 'Hervatten',
  mcp: 'MCP',
  image: 'Beelden',
  login: 'Aanmelden',
  overview: 'Overzicht',
}
function valid(r: RuntimeReport, provider: string): boolean {
  if (
    !r ||
    typeof r !== 'object' ||
    Object.keys(r).some(
      (k) =>
        !['schema', 'provider', 'version', 'platform', 'digest', 'observed', 'hints', 'snapshot'].includes(
          k,
        ),
    )
  )
    return false
  const s = r.snapshot
  return (
    r.provider === provider &&
    r.schema === 'lds.runtime/v1' &&
    typeof r.digest === 'string' &&
    /^[a-f0-9]{64}$/.test(r.digest) &&
    typeof r.platform === 'string' &&
    /^(linux|darwin|windows)\/(amd64|arm64)$/.test(r.platform) &&
    typeof r.version === 'string' &&
    /^\d{1,5}\.\d{1,5}\.\d{1,7}$/.test(r.version) &&
    typeof r.observed === 'string' &&
    /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d{1,9})?Z$/.test(r.observed) &&
    Number.isFinite(Date.parse(r.observed)) &&
    Array.isArray(r.hints) &&
    r.hints.length <= 7 &&
    r.hints.every((h) => typeof h === 'string' && Object.hasOwn(captions, h)) &&
    (s === undefined ||
      (!!s &&
        provider === 'multica' &&
        Object.keys(s).length === 4 &&
        Number.isInteger(s.agents) &&
        Number.isInteger(s.issues) &&
        typeof s.lab === 'boolean' &&
        typeof s.more === 'boolean'))
  )
}
function Observation({ r }: { r: RuntimeReport }) {
  const s = r.snapshot
  return (
    <div className="reading">
      <h3>
        Versie {r.version} · {r.platform}
      </h3>
      <span>Gemeten op {fmt(r.observed)}</span>
      <div className="digest">
        <span>SHA-256</span>
        <code>{r.digest}</code>
        <CopyText text={r.digest} label="Kopieer programmacontrole" />
      </div>
      <p>
        Vermeld in de programmahulp ·{' '}
        {r.hints.map((h) => captions[h]).join(' · ') || 'Geen herkende aanwijzingen'}
      </p>
      {s && (
        <div className="readCounts">
          <b>{s.lab ? 'Lokale simulator' : 'Leesproef'}</b>
          <span>{s.agents} agentvermeldingen</span>
          <span>
            {s.issues} {s.issues === 1 ? 'melding' : 'meldingen'}
            {s.more ? ' op de eerste pagina' : ''}
          </span>
        </div>
      )}
    </div>
  )
}
function CheckForm({ w, provider }: { w: Work; provider: string }) {
  const info = w.state.providers.find((v) => v.id === provider)!
  const current = w.state.runtime_checks?.[provider]
  const [problem, setProblem] = useState(''),
    [selection, setSelection] = useState<RuntimeReport>()
  const cmd = 'lds-koppeling -dienst ' + provider + ' -programma /pad/naar/programma > controle.json'
  async function choose(file?: File) {
    setProblem('')
    setSelection(undefined)
    if (!file) return
    try {
      if (file.size > 4096) throw Error()
      const r: RuntimeReport = JSON.parse(await file.text())
      if (!valid(r, provider)) throw Error()
      setSelection(r)
    } catch {
      setProblem('Kies het juiste CLI-rapport van deze dienst, zonder extra velden. Maximaal 4 KiB.')
    }
  }
  async function save() {
    if (!selection) return
    if (
      await w.act(async () => {
        await api('runtime-checks', selection)
      }, 'Diagnose opgeslagen')
    )
      setSelection(undefined)
  }
  async function remove() {
    if (
      !current ||
      window.prompt('Alleen de diagnose wordt verwijderd. Typ ' + info.name + ' ter bevestiging.') !==
        info.name
    )
      return
    await w.act(async () => {
      await api('runtime-checks/' + provider + '/remove', {
        confirm: provider,
        digest: current.report.digest,
      })
    }, 'Diagnose verwijderd')
  }
  return (
    <div className="runtimeForm">
      <p>{info.help}</p>
      <div className="readCounts">
        <span>Aanmelding onbekend</span>
        <span>Resterend tegoed onbekend</span>
        <span>Extra budget € 0</span>
        <Badge state="BLOCKED" />
      </div>
      {current && (
        <section aria-label="Opgeslagen diagnose" className="stored">
          <div className="pair">
            <b>Opgeslagen diagnose</b>
            <button type="button" disabled={w.busy} onClick={remove}>
              <Trash2 size={15} />
              Verwijder meting
            </button>
          </div>
          <Observation r={current.report} />
        </section>
      )}
      <details key={current?.received || 'nieuw'}>
        <summary>
          <ChevronRight size={14} />
          {current ? 'Nieuwe meting inlezen' : 'Meting inlezen'}
        </summary>
        <div className="reading">
          <h3>1 · Controleer op de afzonderlijke runtime</h3>
          <p>
            Vervang het voorbeeldpad door het absolute pad van het gecontroleerde programma. Voer de
            controle zonder netwerk uit. Het hulpprogramma leest de versie en helptekst met een leeg
            profiel.
          </p>
          <div className="digest">
            <code>{cmd}</code>
            <CopyText text={cmd} label="Kopieer controleopdracht" />
          </div>
          <h3>2 · Kies het JSON-bestand</h3>
          <label className="checkInput">
            <FileUp size={16} />
            CLI-rapport
            <input
              aria-label="CLI-rapport"
              type="file"
              accept=".json,application/json"
              onChange={async (e) => {
                const f = e.target.files?.[0]
                e.target.value = ''
                await choose(f)
              }}
            />
          </label>
          {problem && (
            <div className="error" role="alert">
              {problem}
            </div>
          )}
          {selection && (
            <>
              <h3>3 · Controleer de meting</h3>
              <Observation r={selection} />
              <div className="actions">
                <button type="button" onClick={() => setSelection(undefined)}>
                  Selectie wissen
                </button>
                <button type="button" className="primary" disabled={w.busy} onClick={save}>
                  Diagnose opslaan
                </button>
              </div>
            </>
          )}
        </div>
      </details>
    </div>
  )
}
export function RuntimeChecks({ w }: { w: Work }) {
  const [id, select] = useState('multica')
  return (
    <div className="gapTop">
      <Panel
        title={
          <>
            <Terminal size={19} />
            Diagnose van programma’s
          </>
        }
        className="runtime"
      >
        <div className="runtimeBody">
          <label>
            Dienst voor controle
            <select value={id} onChange={(e) => select(e.target.value)}>
              {w.state.providers.map((v) => (
                <option key={v.id} value={v.id}>
                  {v.name}
                  {w.state.runtime_checks?.[v.id] ? ' · meting opgeslagen' : ''}
                </option>
              ))}
            </select>
          </label>
          <CheckForm key={id} w={w} provider={id} />
          <p className="fine">
            Een momentopname bevestigt geen aanmelding of beschikbaar tegoed. Een meting geeft geen
            uitvoerrechten. Voer hier nooit aanmeldgegevens in.
          </p>
        </div>
      </Panel>
    </div>
  )
}
