import { useState, type FormEvent } from 'react'
import { ArrowRight, ChevronRight, Eye, EyeOff, KeyRound, LockKeyhole } from 'lucide-react'
import { api, ApiError, type Session } from './model'
import { Brand, Submit, Trust } from './common'
export function Layers() {
  return (
    <svg className="layers" viewBox="0 0 540 330" fill="none" aria-hidden="true">
      <defs>
        <pattern id="grid" width="56" height="28" patternUnits="userSpaceOnUse">
          <path d="M0 0 56 28M56 0 0 28" stroke="#abd2de" opacity=".13" strokeWidth=".8" />
        </pattern>
        <linearGradient id="top" x1="0" x2="1" y2="1">
          <stop stopColor="#d2ff88" />
          <stop offset="1" stopColor="#88d353" />
        </linearGradient>
        <linearGradient id="under">
          <stop stopColor="#2b4350" />
          <stop offset="1" stopColor="#244152" />
        </linearGradient>
      </defs>
      <path fill="url(#grid)" d="M2 32H538V310H2z" />
      <g stroke="#86c8bc" strokeWidth="1.5" opacity=".83">
        <path d="m75 105 85 43m220 10 92-46M85 236l90-45m185 10 59 30 55-28" strokeDasharray="5 5" />
        <circle cx="75" cy="105" r="6" />
        <circle cx="472" cy="112" r="6" />
        <circle cx="85" cy="236" r="6" />
        <circle cx="474" cy="203" r="6" />
      </g>
      {[2, 1, 0].map((n) => (
        <g
          key={n}
          transform={'translate(0 ' + n * 49 + ')'}
          strokeLinejoin="round"
          strokeWidth="1.4"
          stroke={n ? '#69958d' : '#ccff89'}
        >
          <path d="M125 106v19l145 73 145-73v-19L270 36z" fill={n ? '#142d39' : '#689a49'} />
          <path d="M270 179v19l145-73v-19z" fill={n ? '#193748' : '#81bf50'} />
          <path d="m125 106 145-73 145 73-145 73z" fill={n ? 'url(#under)' : 'url(#top)'} />
          {n === 0 && (
            <path
              d="m246 82-47 24 68 35 71-36-15-8-56 28-37-19 32-16zm34 2-23 12 16 8 24-12z"
              fill="#192f32"
              stroke="none"
            />
          )}
          {[0, 1, 2].map((x) => (
            <circle key={x} cx={386 - x * 9} cy={131 + x * 4.5} r={1.6} fill="#bff37b" stroke="none" />
          ))}
        </g>
      ))}
    </svg>
  )
}
export function Auth({ session, refresh }: { session: Session; refresh: () => Promise<void> }) {
  const [working, setWorking] = useState(false),
    [error, setError] = useState(''),
    [show, setShow] = useState(false)
  const start = session.bootstrap
  const [activation, setActivation] = useState('')
  const [code, setCode] = useState('')
  async function generate() {
    const hex = (b: Uint8Array) => Array.from(b, n => n.toString(16).padStart(2, '0')).join('')
    const value = hex(crypto.getRandomValues(new Uint8Array(32)))
    const bytes = new TextEncoder().encode(JSON.stringify(['start', session.installation, value]))
    setActivation(hex(new Uint8Array(await crypto.subtle.digest('SHA-256', bytes))))
    setCode(value)
  }
  async function send(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    setWorking(true)
    setError('')
    try {
      await api(start ? 'bootstrap' : 'login', Object.fromEntries(new FormData(e.currentTarget)))
      await refresh()
    } catch (e) {
      setError(
        e instanceof ApiError && (e.status === 0 || e.status >= 500)
          ? 'Studio is tijdelijk onbereikbaar. Controleer de verbinding en probeer het opnieuw.'
          : start
            ? (e as Error).message
            : 'Controleer je gebruikersnaam, wachtwoord en eventuele verificatiecode.',
      )
    } finally {
      setWorking(false)
    }
  }
  return (
    <div className="auth">
      <section className="art" aria-label="Over Leon Development Studio">
        <Brand />
        <div className="intro">
          <Layers />
          <h1>
            Van idee tot
            <br />
            <em>geteste versie.</em>
          </h1>
          <p>Beheer je code, volg elke bouwstap en bepaal zelf welke versie je vrijgeeft.</p>
        </div>
        <Trust />
      </section>
      <main className="signin">
        <div className="loginBox">
          <div className="loginMark">
            <KeyRound size={23} />
          </div>
          <div className="eyebrow">LEON DEVELOPMENT STUDIO</div>
          <h1>{start ? 'Richt je studio in' : 'Welkom terug'}</h1>
          <p>
            {start
              ? 'Maak het eerste beheerdersaccount met de eenmalige startcode.'
              : 'Meld je aan bij je eigen werkplaats.'}
          </p>
          {start && session.installation && (
            <details>
              <summary>Activeren via TrueNAS Apps</summary>
              <p>Vergelijk eerst de SHA-256 van het certificaat met het app-log. Maak de code alleen in je eigen browser.</p>
              <button type="button" onClick={generate}>Nieuwe startcode maken</button>
              {activation && <>
                <label>Privéstartcode · bewaar tijdelijk in je wachtwoordkluis
                  <input readOnly type="password" autoComplete="off" value={code} onFocus={e=>e.target.select()} />
                </label>
                <button type="button" onClick={()=>navigator.clipboard.writeText(code)}>Startcode kopiëren</button>
                <label>Controlewaarde voor LDS_ACTIVATION_SHA256
                  <input readOnly value={activation} onFocus={e=>e.target.select()} />
                </label>
                <p>Bewaar alleen de controlewaarde in Apps → Edit. Open na de herstart de portal en gebruik binnen 30 minuten de privéstartcode.</p>
              </>}
            </details>
          )}
          <form onSubmit={send} className="stack">
            {start && (
              <label>
                Startcode
                <input
                  required
                  type="password"
                  autoComplete="off"
                  name="code"
                  placeholder="Eenmalige code"
                />
                <small>{session.installation ? 'Gebruik je privéstartcode na het opslaan van de controlewaarde.' : 'Je vindt de code in het bestand startcode in de gegevensmap van de studio.'}</small>
              </label>
            )}
            <label>
              Gebruikersnaam
              <input
                required
                name="login"
                autoComplete="username"
                pattern="[a-z][a-z0-9._\-]{2,39}"
                placeholder="Gebruikersnaam"
              />
              {start && <small>Begin met een kleine letter. Gebruik 3 tot 40 tekens.</small>}
            </label>
            <label>
              Wachtwoord
              <div className="inputIcon">
                <input
                  name="password"
                  type={show ? 'text' : 'password'}
                  required
                  minLength={14}
                  maxLength={256}
                  placeholder={start ? 'Minimaal 14 tekens' : 'Vul je wachtwoord in'}
                  autoComplete={start ? 'new-password' : 'current-password'}
                />
                <button
                  type="button"
                  className="icon"
                  aria-label={show ? 'Verberg wachtwoord' : 'Toon wachtwoord'}
                  onClick={() => setShow(!show)}
                >
                  {show ? <EyeOff size={17} /> : <Eye size={17} />}
                </button>
              </div>
            </label>
            {!start && (
              <details>
                <summary>
                  <ChevronRight size={14} />
                  Verificatiecode gebruiken
                </summary>
                <input
                  aria-label="Verificatiecode"
                  name="otp"
                  inputMode="numeric"
                  autoComplete="one-time-code"
                  placeholder="6 cijfers"
                />
              </details>
            )}
            {error && (
              <div role="alert" className="error">
                {error}
              </div>
            )}
            <Submit busy={working}>
              {start ? 'Studio activeren' : 'Aanmelden'} <ArrowRight size={17} />
            </Submit>
          </form>
          <div className="loginFoot">
            <LockKeyhole size={14} />
            Lokale aanmelding<span>v{session.version}</span>
          </div>
        </div>
      </main>
    </div>
  )
}
