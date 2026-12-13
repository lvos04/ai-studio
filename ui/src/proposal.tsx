import type { Field } from './model'
import type { ReactNode } from 'react'
import { ArrowRight, CircleCheck, Download, FileCheck2, GitBranch, X } from 'lucide-react'
import { Commit, Modal, Note } from './common'
import { href, label, programName, short, sha256 as sha256Of } from './model'

type Step = {
  kind: string
  label: string
  role: string
  needs: string[]
  program?: { id: string; version: string }
}
export type Proposal = {
  schema: 'lds.plan/v1'
  project: string
  name: string
  commit: string
  goal: string
  target: string
  profile: string
  recipe: string
  fields?: Field[]
  browser_contract?: string
  budget: number
  minutes: number
  max_requests: number
  risk: string
  blocked?: string
  requirements: string[]
  steps: Step[]
  assumptions: string[]
  tests: string[]
  outputs: string[]
  excluded: string[]
}
export type Proposed = { plan: Proposal; sha256: string }

// Lees de vastgelegde verwijzing uit de projecttoestand. De webweergave en
// de download moeten exact dezelfde bytes behandelen.
export async function savedPlan(ref: { id: string; sha256: string }, project: string): Promise<Proposed> {
  const result = await fetch(href(ref.id), { credentials: 'same-origin', cache: 'no-store' })
  if (!result.ok) throw Error('Het uitvoeringsplan is niet beschikbaar.')
  const data = await result.arrayBuffer()
  const digest = await sha256Of(data)
  if (digest !== ref.sha256) throw Error('Het opgeslagen plan wijkt af van de getoetste versie.')
  const plan = JSON.parse(new TextDecoder().decode(data)) as Proposal
  if (plan.schema !== 'lds.plan/v1' || plan.project !== project)
    throw Error('Ongeldig uitvoeringsplan voor dit project.')
  return { plan, sha256: digest }
}

function Lines({ name, items }: { name: string; items: string[] }) {
  if (!items.length) return null
  return (
    <section>
      <h3>{name}</h3>
      <ul>
        {items.map((s, i) => (
          <li key={i}>{s}</li>
        ))}
      </ul>
    </section>
  )
}

export function ProposalDialog({
  value,
  close,
  stored,
  disabled,
  stale,
}: {
  value: Proposed
  close: () => void
  stored?: string
  disabled?: boolean
  stale?: boolean
}) {
  const { plan: p, sha256 } = value
  return (
    <Modal title={stored ? 'Uitvoeringsplan' : 'Voorstel voor je opdracht'} subtitle={p.name} close={close}>
      <div className="proposal">
        <div className="proposalIntro">
          <div className="pair">
            <b>{p.risk}</b>
            <Commit sha={p.commit} />
          </div>
          <p>{p.goal}</p>
          <div className="meta">
            <span>{p.target === 'web' ? label(p.recipe) : p.profile}</span>
            {p.browser_contract && <span>Browserproef op twee breedtes</span>}
            <span>{p.minutes} min</span>
            <span>{p.max_requests} pogingen</span>
            <span>€ {p.budget}</span>
          </div>
        </div>
        {p.fields && (
          <section className="proposalFields">
            <h3>Velden in het formulier</h3>
            {p.fields.map((f) => (
              <div key={f.label}>
                <span>{f.label}</span>
                <b>{label(f.kind)}</b>
              </div>
            ))}
          </section>
        )}
        {p.blocked && <Note kind="warn">{p.blocked}</Note>}
        <div className="proposalGrid">
          <div>
            <section>
              <h3>Eisen</h3>
              {p.requirements.map((req, i) => (
                <div key={i} className="planReq">
                  <code>E{i + 1}</code>
                  <span>{req}</span>
                </div>
              ))}
            </section>
            {!!p.steps.length && (
              <section>
                <h3>
                  <GitBranch size={16} />
                  Volgorde
                </h3>
                <ol>
                  {p.steps.map((step, i) => (
                    <li key={step.kind}>
                      <span>{i + 1}</span>
                      <div>
                        <b>{step.label}</b>
                        <small>
                          {label(step.role)}
                          {step.program &&
                            ' · ' + programName(step.program.id) + ' ' + step.program.version}
                          {step.needs.length > 0 &&
                            ' · na ' +
                              step.needs.map((k) => p.steps.findIndex((s) => s.kind === k) + 1).join(', ')}
                        </small>
                      </div>
                    </li>
                  ))}
                </ol>
              </section>
            )}
            <Lines name="Op te leveren" items={p.outputs} />
          </div>
          <div>
            <Lines name={p.blocked ? 'Ontbrekende controles' : 'Testplan'} items={p.tests} />
            <Lines name="Uitgangspunten" items={p.assumptions} />
            <Lines name="Buiten deze opdracht" items={p.excluded} />
          </div>
        </div>
        <div className="proofLine">
          <FileCheck2 size={16} /> <code>SHA-256 {sha256}</code>
        </div>
        {stale && (
          <Note kind="warn">
            De bron of opdracht is gewijzigd. Bekijk een nieuw voorstel vóór de start.
          </Note>
        )}
        <div className="proposalActions">
          {stored ? (
            <>
              <a href={href(stored)} className="link">
                <Download size={15} />
                Uitvoeringsplan downloaden
              </a>
              <button type="button" onClick={close}>
                Terug
              </button>
            </>
          ) : (
            <>
              <button type="button" onClick={close}>
                Aanpassen
              </button>
              <button type="submit" className="primary" disabled={disabled || stale}>
                {p.blocked ? 'Blokkade vastleggen' : 'Start volgens plan'}
                <ArrowRight size={16} />
              </button>
            </>
          )}
        </div>
      </div>
    </Modal>
  )
}

export function PlanStatus({
  digest,
  stale,
  forget,
}: {
  digest: string
  stale: boolean
  forget: () => void
}) {
  const status: ReactNode = stale ? (
    'De invoer is gewijzigd. Werk het voorstel bij.'
  ) : (
    <>
      Plan bekeken · <code>{short(digest)}</code>
    </>
  )
  return (
    <div className={'planStatus' + (stale ? ' outdated' : '')} role="status">
      <span>
        {!stale && <CircleCheck size={16} />}
        {status}
      </span>
      <button
        type="button"
        className="icon"
        aria-label="Voorstel loslaten"
        title="Voorstel loslaten"
        onClick={forget}
      >
        <X size={15} />
      </button>
    </div>
  )
}
