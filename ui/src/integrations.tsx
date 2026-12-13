import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Cpu, Link2, MessagesSquare, RefreshCw, ShieldCheck, type LucideIcon } from 'lucide-react'
import { api, type Project } from './model'

type Measurement = { status: string; at: string }
type Connections = {
  settings: { proxy: string; engine: string; manager: string }
  hub: string
  link: string
  heartbeat: Measurement
  engine: Measurement
  manager: Measurement
  unreadable: boolean
}

function Reading({ sample }: { sample: Measurement }) {
  const ok = ['beschikbaar', 'bevestigd', 'bereikbaar'].includes(sample.status)
  return (
    <p className="reading" data-ok={ok}>
      {sample.status}
      {!sample.at.startsWith('0001') && ' · ' + new Date(sample.at).toLocaleString('nl-NL')}
    </p>
  )
}

const choices: [keyof Connections['settings'], string, LucideIcon, string][] = [
  ['engine', 'Lokale teksthulp', MessagesSquare,
    'Kies de lokale tekstserver van Zoeken en persoonlijke AI of een compatibele dienst. Studio zoekt het eerste beschikbare profiel. Alleen je losse vraag gaat mee.'],
  ['manager', 'Hardware en GPU', Cpu,
    'Optionele reserveringsadapter via HTTPS. Bereikbaar betekent dat de dienst antwoordt. Pas bij je vraag vraagt Studio rekenruimte aan. Zonder toewijzing wacht je met teksthulp.'],
  ['proxy', 'Leon Gateway', ShieldCheck,
    'Vertrouw alleen het exacte privé-adres van de tussenserver die de doorgifteheaders vervangt. Houd de oorspronkelijke HTTPS-naam en poort aan.'],
]

export function PlatformSettings() {
  const [data, set] = useState<Connections>()
  const [busy, setBusy] = useState(false)
  const [message, show] = useState('')
  useEffect(() => {
    const controller = new AbortController()
    const read = () => api<Connections>('integrations', undefined, controller.signal)
      .then(result => { if (!controller.signal.aborted) set(result) })
      .catch(() => {
        if (!controller.signal.aborted) show('Koppelingen niet opgehaald. Controleer het tijdstip van de laatste meting.')
      })
    if (!busy) void read()
    const timer = window.setInterval(() => { if (!busy) void read() }, 60000)
    return () => { controller.abort(); window.clearInterval(timer) }
  }, [busy])
  async function change(action: string, form?: HTMLFormElement) {
    if (busy) return
    setBusy(true)
    show('')
    const fields = form ? Object.fromEntries(new FormData(form)) : {}
    if (action === 'enroll') form?.reset()
    try {
      const current = await api<Connections>('integrations', { action, ...fields })
      set(current)
      show(action === 'check' ? 'Controle afgerond. Bekijk de meting per dienst.' : 'Instellingen opgeslagen.')
    } catch (e) {
      show(e instanceof Error ? e.message : 'Wijzigen is niet gelukt.')
    } finally {
      setBusy(false)
    }
  }
  return (
    <section className="peilSettings" aria-label="Koppelingen">
      <div className="pair">
        <h2>Koppelingen</h2>
        <button disabled={busy} onClick={() => change('check')}><RefreshCw size={16}/> Nu controleren</button>
      </div>
      <p>Alle diensten zijn optioneel. Je webprojecten blijven lokaal werken. Maak een adres leeg en sla op om die dienst uit te schakelen.</p>
      <p role="status">{busy ? 'Bezig met controleren…' : message}</p>
      {data?.unreadable && <p role="alert">Controleer de rechten en integratiebestanden. Koppelingen staan uit.</p>}
      {data && !data.unreadable && (
        <div className="peilGrid">
          {choices.map(([key, title, Icon, description]) => (
            <form key={key} onSubmit={e => { e.preventDefault(); change(key, e.currentTarget) }}>
              <h3><Icon size={20}/> {title}</h3>
              <p>{description}</p>
              {!data.settings[key] ? <p>Uitgeschakeld</p> : key === 'proxy' ?
                <p>Een tussenserver ingesteld</p> : <Reading sample={data[key]} />}
              <label>{key === 'proxy' ? 'Vertrouwd proxyadres' : 'Basisadres zonder pad'}
                <input name="address" type={key === 'proxy' ? 'text' : 'url'} defaultValue={data.settings[key]}
                  placeholder={key === 'proxy' ? 'Geen proxy' : 'https://dienst.invalid'} autoComplete="off"/>
              </label>
              <button disabled={busy}>{title} opslaan</button>
            </form>
          ))}
          <form onSubmit={e => { e.preventDefault(); change('enroll', e.currentTarget) }}>
            <h3><Link2 size={20}/> Centrale Hub</h3>
            <p>Deel alleen de status en aantallen. Controleer de vingerafdruk in de Hub voordat je koppelt.</p>
            <p>{data.link || 'Zelfstandig'} {data.hub}</p>
            {data.link === 'gekoppeld' ? <>
              <Reading sample={data.heartbeat}/>
              <button type="button" disabled={busy} onClick={()=>change('unlink')}>Lokaal ontkoppelen</button>
              <p>Trek de registratie ook in de Hub in.</p>
            </> : <>
              <label>Hub-adres via HTTPS<input required name="address" type="url" autoComplete="off"/></label>
              <label>Vingerafdruk van de sleutelset<input required name="fingerprint" maxLength={19} autoComplete="off"/></label>
              <label>Koppelcode of inschrijftoken<input required name="code" type="password" autoComplete="off" maxLength={47}/></label>
              <button disabled={busy}>Hub koppelen</button>
            </>}
          </form>
        </div>
      )}
    </section>
  )
}

export function LocalHelp({ project }: { project: Project }) {
  const [data, set] = useState<Connections>()
  const [answer, display] = useState('')
  const [busy, wait] = useState(false)
  const pending = useRef<AbortController | null>(null)
  useEffect(() => {
    const controller = new AbortController()
    api<Connections>('integrations', undefined, controller.signal).then(set).catch(() => {})
    return () => { controller.abort(); pending.current?.abort() }
  }, [])
  if (!data?.settings.engine || project.source !== 'nieuw' || project.target !== 'web') return null
  async function ask(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    if (busy) return
    const controller = new AbortController()
    pending.current = controller
    const text = new FormData(e.currentTarget).get('text')
    wait(true)
    display('')
    try {
      const reply = await api<{ reply: string }>('local-ai', { project: project.id, commit: project.sha, text }, controller.signal)
      if (!controller.signal.aborted) display(reply.reply)
    } catch (e) {
      display(controller.signal.aborted ? 'Vraag gestopt.' : (e as Error).message)
    } finally {
      wait(false)
    }
  }
  return (
    <details className="peilSettings">
      <summary>Lokale teksthulp</summary>
      <Reading sample={data.engine}/>
      <form onSubmit={ask}>
        <label>Tijdelijke vraag
          <textarea name="text" required maxLength={500} disabled={busy} />
        </label>
        <p>Maximaal 500 bytes. Alleen deze tekst wordt verstuurd. Het antwoord verdwijnt bij het verlaten van de pagina en start geen taken.</p>
        <button disabled={busy}>Lokaal vragen</button>
        {busy && <button type="button" onClick={()=>pending.current?.abort()}>Vraag stoppen</button>}
        <output aria-live="polite">{busy ? 'Wachten op antwoord…' : answer}</output>
      </form>
    </details>
  )
}
