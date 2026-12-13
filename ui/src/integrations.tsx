import { useEffect, useRef, useState, type FormEvent } from 'react'
import { Copy, KeyRound, Cpu, Link2, MessagesSquare, RefreshCw, ShieldCheck, type LucideIcon } from 'lucide-react'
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
  key_active: boolean
  first_allowed: boolean
  fingerprint: string
  storage_pending: boolean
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
  const [fallback, setFallback] = useState('')
  useEffect(() => {
    if (!fallback) return
    const id = window.setTimeout(() => setFallback(''), 30000)
    return () => window.clearTimeout(id)
  }, [fallback])
  async function manage(action: 'copy' | 'rotate' | 'revoke') {
    if (busy) return
    if (action !== 'copy' && !window.confirm('De huidige API-key vervalt meteen. Doorgaan?')) return
    setBusy(true)
    setFallback('')
    try {
      const result = await api<{ api_key?: string }>('integrations/key', { action })
      if (result.api_key) {
        try {
          await navigator.clipboard.writeText(result.api_key)
          show('API-key gekopieerd. Plak deze in de andere app.')
        } catch {
          setFallback(result.api_key)
          show('Automatisch kopiëren is geblokkeerd. Selecteer de sleutel in de kaart.')
        }
      } else {
        show(action === 'rotate' ? 'API-key vernieuwd. Kopieer de nieuwe sleutel naar de gekoppelde app.' : 'API-key ingetrokken.')
      }
    } catch (e) {
      show(e instanceof Error ? e.message : 'De sleutel kon niet worden bijgewerkt.')
    } finally {
      setBusy(false)
    }
  }
  async function change(action: string, form?: HTMLFormElement) {
    if (busy) return
    setBusy(true)
    show('')
    const fields = form ? Object.fromEntries(new FormData(form)) : {}
    const key = form?.querySelector<HTMLInputElement>('input[name="api_key"]')
    if (key) key.value = ''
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
      <p>Alle diensten zijn optioneel. Je webprojecten blijven lokaal werken. Gebruik voor koppelingen een lokale HTTPS-URL zonder pad.</p>
      <p role="status">{busy ? 'Bezig met controleren…' : message}</p>
      {data?.storage_pending && <p role="alert">Hub geblokkeerd. Studio probeert de blokkade opnieuw op te slaan.</p>}
      {data?.unreadable && <p role="alert">Controleer de rechten en integratiebestanden. Koppelingen staan uit.</p>}
      {data && !data.unreadable && (
        <div className="peilGrid">
          <article className="keyCard">
            <h3><KeyRound size={20}/> Eigen API-key</h3>
            <p>Geef een andere app alleen leesrecht op de status van Studio. Plak de sleutel uitsluitend in een vertrouwde app.</p>
            <p className="reading" data-ok={data.key_active}>{data.key_active ? 'Actief' : 'Nog geen actieve sleutel'}</p>
            <button disabled={busy} onClick={() => manage('copy')}><Copy size={16}/> API-key kopiëren</button>
            {data.key_active && <div className="pair">
              <button className="secondary" disabled={busy} onClick={() => manage('rotate')}>Vernieuwen</button>
              <button className="secondary" disabled={busy} onClick={() => manage('revoke')}>Intrekken</button>
            </div>}
            {fallback && <label>Handmatig kopiëren · verdwijnt na 30 seconden
              <input readOnly value={fallback} onFocus={e => e.currentTarget.select()} onBlur={() => setFallback('')}/>
            </label>}
          </article>
          {(['enroll', 'engine'] as const).map(action => {
            const hub = action === 'enroll'
            const title = hub ? 'Centrale Hub' : 'Local AI Engine'
            const url = hub ? data.hub : data.settings.engine
            return (
              <form key={action + url} aria-label={title} onSubmit={e => { e.preventDefault(); change(action, e.currentTarget) }}>
                <h3>{hub ? <Link2 size={20}/> : <MessagesSquare size={20}/>} {title}</h3>
                <p>{hub ? 'Deel status en aantallen. Gebruik de eenmalige API-key uit de Hub voor Studio.' :
                  'Stel een losse tekstvraag vanuit een webproject. Alleen je vraag gaat naar de lokale dienst.'}</p>
                {hub ? <p>{data.link || 'Zelfstandig'} {url}</p> :
                  url ? <Reading sample={data.engine}/> : <p>Uitgeschakeld</p>}
                {hub && !data.first_allowed ? <>
                  {data.link === 'gekoppeld' && <><Reading sample={data.heartbeat}/><p>Vingerafdruk {data.fingerprint}</p></>}
                  <p>Ontkoppelen of opnieuw koppelen gaat via de Centrale Hub.</p>
                </> : <>
                  <label>URL
                    <input name="address" type="url" required autoComplete="off" defaultValue={url}
                      placeholder={hub ? 'https://hub.invalid' : 'https://tekst.invalid'}/>
                  </label>
                  <label>API-key
                    <input name="api_key" type="password" required maxLength={512} autoComplete="off" spellCheck={false}/>
                  </label>
                  {hub && <label>Hub-vingerafdruk
                    <input name="fingerprint" required maxLength={64} autoComplete="off" spellCheck={false}
                      placeholder="XXXX-XXXX-XXXX-XXXX"/>
                    Neem de vingerafdruk over uit je vertrouwde Hub-sessie.
                  </label>}
                  <button disabled={busy}>Verbinding testen en koppelen</button>
                  {!hub && url && <button className="secondary" type="button" disabled={busy} onClick={() => change('engine')}>Teksthulp ontkoppelen</button>}
                </>}
              </form>
            )
          })}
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
