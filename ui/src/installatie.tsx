import { useRef, useState, type ChangeEvent } from 'react'
import { ChevronRight, Download, FileCheck2, FileSearch, TriangleAlert } from 'lucide-react'
import { CopyText } from './common'
import { sha256, type InstallProfile, type WebImage } from './model'

export function Installation({
  image,
  profile,
  id,
}: {
  image: WebImage
  profile: InstallProfile
  id: string
}) {
  const [filename, setFilename] = useState('')
  const [reading, setReading] = useState(false)
  const [result, setResult] = useState('')
  const [error, setError] = useState('')
  const sequence = useRef(0)
  async function check(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0]
    if (!file) return
    const generation = ++sequence.current
    e.target.value = ''
    setFilename(file.name)
    setReading(true)
    setResult('')
    setError('')
    try {
      if (!file.size || file.size > 9 * 1024 * 1024) {
        setError('Kies het uitgegeven TAR-bestand van maximaal 9 MiB.')
        return
      }
      const digest = await sha256(await file.arrayBuffer())
      if (sequence.current !== generation) return
      if (
        digest === image.archive_sha256 &&
        digest === profile.archive_sha256 &&
        profile.digest === image.digest
      )
        setResult('Het archief komt overeen met deze uitgave.')
      else
        setError(
          'Dit bestand hoort niet bij deze uitgave. Controleer de versie en download het archief opnieuw.',
        )
    } catch {
      if (sequence.current === generation)
        setError('Het bestand kon niet lokaal worden gecontroleerd. Kies de download opnieuw.')
    } finally {
      if (sequence.current === generation) setReading(false)
    }
  }
  return (
    <section className="installation" aria-label="Installatie voorbereiden">
      <p id={'archief-' + id}>Kies het gedownloade TAR-bestand. De controle gebeurt hier in je browser.</p>
      <label className="fileButton">
        <FileSearch size={16} aria-hidden />
        Archief controleren
        <input
          type="file"
          accept=".tar"
          aria-label="Archief controleren"
          aria-describedby={'archief-' + id}
          onChange={check}
        />
      </label>
      {filename && <bdi className="archiveName">{filename}</bdi>}
      {reading && <p role="status">SHA-256 berekenen…</p>}
      {result && (
        <p role="status" className="fileMatch">
          <FileCheck2 size={16} />
          {result}
        </p>
      )}
      {error && (
        <p role="alert" className="fileMismatch">
          <TriangleAlert size={16} />
          {error}
        </p>
      )}
      <details>
        <summary>
          <ChevronRight size={14} />
          Velden voor de Custom App-wizard
        </summary>
        <p>
          {profile.system} · {profile.catalog}. Dit is een invulvoorbeeld voor een apart lab. Er is niets
          verstuurd of geïnstalleerd.
        </p>
        <dl>
          <dt>Application Name</dt>
          <dd>{profile.app_name}</dd>
          <dt>Repository</dt>
          <dd>{profile.repository}</dd>
          <dt>Tag</dt>
          <dd>
            {profile.tag} <CopyText text={profile.tag} label="Kopieer tag met digest" />
          </dd>
          <dt>Custom User</dt>
          <dd>
            User ID {profile.user} · Group ID {profile.group}
          </dd>
          <dt>Ports</dt>
          <dd>
            {profile.protocol.toUpperCase()} · Host Port {profile.host_port} → Container Port{' '}
            {profile.container_port}
          </dd>
          <dt>Resource Limits</dt>
          <dd>
            {profile.cpus} CPU · {profile.memory_mb} MB
          </dd>
          <dt>Timezone</dt>
          <dd>{profile.timezone}</dd>
          <dt>Restart Policy</dt>
          <dd>Unless Stopped</dd>
          <dt>Healthcheck</dt>
          <dd>Ingebouwd · {profile.health}</dd>
        </dl>
        <p>
          Vervang het voorbeeldregister door je eigen gecontroleerde testregister. Controleer de digest en
          de vrije poort. Gebruik geen hostnetwerk, extra rechten, volumes of apparaten. De webapp heeft
          zelf geen toegangscontrole.
        </p>
        <a className="button" download href={'/v1/releases/' + id + '/image-profile'}>
          <Download size={15} />
          Wizardprofiel
        </a>
      </details>
    </section>
  )
}
