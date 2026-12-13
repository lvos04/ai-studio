import { useState, type FormEvent } from 'react'
import { ChevronRight, Download, ClipboardCheck } from 'lucide-react'
import { api, fmt, href, type Goal, type Work } from './model'
import { ProposalDialog, savedPlan, type Proposed } from './proposal'
import { Badge, Commit, Modal, Submit } from './common'

export function Requirements({ w, g }: { w: Work; g: Goal }) {
  const [plan, setPlan] = useState<Proposed>()
  const [index, setIndex] = useState<number>()
  const [error, setError] = useState('')
  const isReviewer = g.state === 'WAITING_REVIEW' && w.user.role === 'reviewer'
  const reviewed = Object.keys(g.reviews ?? {}).length
  const proof =
    g.plan
      ?.map((id) => w.state.studio.jobs[id])
      .filter((j) => j.sha === g.sha && j.evidence && ['verificatie', 'review'].includes(j.kind)) ?? []
  const id = 'E' + ((index ?? 0) + 1)
  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = Object.fromEntries(new FormData(e.currentTarget))
    setError('')
    try {
      await api('reviews', { ...data, requirement: id, goal: g.id, commit: g.sha, digest: g.digest })
      setIndex(undefined)
      await w.refresh()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Kon de beoordeling niet opslaan.')
    }
  }
  return (
    <>
      {plan && g.proposal && (
        <ProposalDialog value={plan} stored={g.proposal.id} close={() => setPlan(undefined)} />
      )}
      <details className="reqs" open={isReviewer || undefined}>
        <summary>
          <ChevronRight size={15} /> Eisen ({g.requirements.length}){' '}
          {g.require_review && <span className="muted">{reviewed} beoordeeld</span>}
        </summary>
        {g.requirements.map((r, i) => {
          const key = 'E' + (i + 1),
            result = g.reviews?.[key]
          return (
            <div key={i} className="requirement">
              <code>{key}</code>
              <div className="eis">
                <span>{r}</span>
                {result && (
                  <div className="eisResult">
                    <div className="pair">
                      <Badge state={result.verdict} />
                      <small>{fmt(result.created)}</small>
                    </div>
                    <p>
                      <b>Proef</b> {result.procedure}
                    </p>
                    <p>
                      <b>Waarneming</b> {result.observation}
                    </p>
                    <a className="link" href={href(result.evidence)}>
                      <Download size={14} />
                      Beoordelingsbewijs {key}
                    </a>
                  </div>
                )}
                {isReviewer && !result && (
                  <button
                    className="link"
                    onClick={() => {
                      setIndex(i)
                      setError('')
                    }}
                  >
                    <ClipboardCheck size={15} />
                    Toets {key}
                  </button>
                )}
              </div>
            </div>
          )
        })}
        <div className="trace">
          <Commit sha={g.sha} />
          {g.proposal && (
            <button
              className="link"
              type="button"
              onClick={() => w.act(async () => setPlan(await savedPlan(g.proposal!, g.project)))}
            >
              Uitvoeringsplan
            </button>
          )}
          <a
            className="link"
            href={'/v1/goals/' + g.id + '/requirements'}
            download={'eisen-' + g.sha.slice(0, 8) + '.json'}
          >
            <Download size={14} />
            Eisenrapport
          </a>
          {proof.map((j) => (
            <a key={j.id} className="link" href={href(j.evidence!)}>
              {j.label}
            </a>
          ))}
          {!g.require_review && <span>Geen aparte functieproef vastgelegd.</span>}
        </div>
      </details>
      {index !== undefined && (
        <Modal
          title={'Toets ' + id}
          subtitle={w.state.studio.projects[g.project].name}
          close={() => setIndex(undefined)}
        >
          <form className="stack" onSubmit={save}>
            <p>{g.requirements[index]}</p>
            <Commit sha={g.sha} />
            {g.proposal && (
              <button
                className="link"
                type="button"
                onClick={() => w.act(async () => setPlan(await savedPlan(g.proposal!, g.project)))}
              >
                Uitvoeringsplan
              </button>
            )}
            <label>
              Uitgevoerde proef
              <textarea
                name="procedure"
                rows={2}
                required
                maxLength={520}
                placeholder="Welke stappen heb je uitgevoerd?"
              />
            </label>
            <label>
              Waarneming
              <textarea
                name="observation"
                rows={2}
                required
                maxLength={520}
                placeholder="Wat gebeurde er in de preview?"
              />
            </label>
            <label>
              Oordeel
              <select name="verdict" required defaultValue="">
                <option value="" disabled>
                  Kies je oordeel
                </option>
                <option value="ACCEPTED">Aanvaard</option>
                <option value="REJECTED">Afgewezen</option>
              </select>
            </label>
            <p className="fine">
              Een afwijzing blokkeert deze opdracht. Je oordeel blijft bij de getoetste versie bewaard.
            </p>
            {error && (
              <div className="error" role="alert">
                {error}
              </div>
            )}
            <Submit busy={w.busy}>Oordeel vastleggen</Submit>
          </form>
        </Modal>
      )}
    </>
  )
}
