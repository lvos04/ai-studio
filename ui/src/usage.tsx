import { useEffect, useState } from 'react'
import { Download, RefreshCw } from 'lucide-react'
import { api, fmt, label, programName, type Work } from './model'
import { Note, Panel } from './common'

type Entry = {
  program?: string
  program_version?: string
  program_sha256?: string
  project: string
  role: string
  assignments: number
  jobs: number
  last: string
}
type Usage = {
  source: 'planner'
  confidence: 'observed'
  provider: 'lokaal'
  external_quota: 'UNKNOWN_QUOTA'
  entries: Entry[]
  assignments: number
  jobs: number
  cost_cents: number
  allowed_paid_cents: number
}
function Telling({ n, omschrijving }: { n: number; omschrijving: string }) {
  return (
    <div>
      <span>{omschrijving}</span>
      <b>{n.toLocaleString('nl-NL')}</b>
    </div>
  )
}
export function UsagePanel({ w }: { w: Work }) {
  const [usage, setUsage] = useState<Usage | null>(null)
  const [error, setError] = useState('')
  const [query, refresh] = useState(0)
  const [project, selectProject] = useState('')
  const queue = Object.values(w.state.studio.goals).reduce((sum, g) => sum + g.used, 0)
  useEffect(() => {
    const controller = new AbortController()
    setError('')
    void api<Usage>('usage', undefined, controller.signal)
      .then((result) => {
        if (!controller.signal.aborted) setUsage(result)
      })
      .catch((e: unknown) => {
        if (!controller.signal.aborted) setError(e instanceof Error ? e.message : 'Geen meting beschikbaar')
      })
    return () => controller.abort()
  }, [query, queue])
  const projects = w.state.studio.projects
  const aggregate = usage?.entries.find((row) => row.role === 'totaal' && row.project === project)
  const visible =
    usage?.entries.filter((row) =>
      project ? row.project === project && row.role !== 'totaal' : row.role === 'totaal',
    ) ?? []
  const attempts = project ? (aggregate?.assignments ?? 0) : (usage?.assignments ?? 0)
  const jobs = project ? (aggregate?.jobs ?? 0) : (usage?.jobs ?? 0)
  return (
    <div className="gapTop">
      <Panel
        className="usagePanel"
        title="Taakgebruik"
        action={
          <div className="actions">
            <button onClick={() => refresh(query + 1)} title="Gebruik vernieuwen">
              <RefreshCw size={15} /> Vernieuwen
            </button>
            <a className="button" download="taakgebruik.json" href="/v1/usage">
              <Download size={15} /> Alle metingen
            </a>
          </div>
        }
      >
        {error ? (
          <Note kind="warn">{error}</Note>
        ) : !usage ? (
          <p role="status">Metingen ophalen…</p>
        ) : (
          <>
            <div className="usage-filter">
              <label>
                Gebruik per project
                <select value={project} onChange={(e) => selectProject(e.target.value)}>
                  <option value="">Alle projecten</option>
                  {Object.values(projects)
                    .sort((a, b) => a.name.localeCompare(b.name, 'nl'))
                    .map((p) => (
                      <option key={p.id} value={p.id}>
                        {p.name}
                      </option>
                    ))}
                </select>
              </label>
            </div>
            <div className="facts">
              <Telling omschrijving="Unieke taken" n={jobs} />
              <Telling omschrijving="Toewijzingen" n={attempts} />
              <Telling omschrijving="Opnieuw toegewezen" n={attempts - jobs} />
              <div>
                <span>Betaald budget</span>
                <b>
                  {(usage.allowed_paid_cents / 100).toLocaleString('nl-NL', {
                    style: 'currency',
                    currency: 'EUR',
                  })}
                </b>
              </div>
            </div>
            <div className="usage-rows" aria-live="polite">
              {visible.length ? (
                visible.map((row) => (
                  <div className="resource" key={row.project + row.role + (row.program_sha256 || '')}>
                    <div className="pair">
                      <b>
                        {project
                          ? row.role === 'onbekend'
                            ? 'Rol niet vastgelegd'
                            : label(row.role)
                          : projects[row.project]?.name}
                        {project && row.program && (
                          <>
                            {' '}
                            · {programName(row.program)} {row.program_version}
                          </>
                        )}
                      </b>
                      <span>
                        {row.assignments} {row.assignments === 1 ? 'toewijzing' : 'toewijzingen'}
                      </span>
                    </div>
                    <small>
                      Laatst gemeten op {fmt(row.last)}
                      {row.program_sha256 && (
                        <>
                          {' '}
                          · Offline · <code>{row.program_sha256.slice(0, 12)}</code>
                        </>
                      )}
                    </small>
                  </div>
                ))
              ) : (
                <p>Nog geen taken toegewezen.</p>
              )}
            </div>
            <p className="usage-help">
              De planner telt iedere toewijzing, ook een hervatte taak of een aan een lokaal programma
              toegewezen vraag. Extern quotum en automatische bijbetaling bij de aanbieder zijn onbekend.
              Betaald gebruik via Studio is geblokkeerd.
            </p>
          </>
        )}
      </Panel>
    </div>
  )
}
