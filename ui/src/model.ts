export type Actor = { id: string; name: string; role: string; project: string }
export type User = Actor & { csrf: string; mfa: boolean }
export type Session = { installation?: string; user?: User; bootstrap: boolean; version: string }
export type Entry = { id: string; project: string; created: string }
export type Field = { label: string; kind: string }
export type Starter = {
  id: string
  name: string
  version: string
  license: string
  goal: string
  profile: string
  recipe: string
  fields: Field[]
}
export type Project = {
  starter?: Starter
  last_push: string
  origin_id?: string
  origin_commit?: string
  staging?: string
  versions?: {
    commit: string
    digest: string
    branch: string
    path?: string
    base: string
    kind: string
    created: string
  }[]
  id: string
  name: string
  target: string
  source: string
  base: string
  sha: string
  branch: string
  git: string
  digest: string
  created: string
  updated: string
  files: string[]
}
export type WebImage = {
  name: string
  digest: string
  archive_sha256: string
  config_sha256: string
  runtime_sha256: string
  sbom_sha256: string
  template: string
}
export type Program = {
  id: string
  version: string
  sha256: string
  engine_sha256: string
  data_sha256: string
  dialog_sha256?: string
}
export const programName = (id: string) =>
  id === 'openai' ? 'OpenAI' : id === 'opencode' ? 'OpenCode' : id
export type BrowserScreen = {
  width: number
  height: number
  checks: string[] | null
  failed?: string
  denied: number
  errors: number
  id: string
  sha256: string
}
export type BrowserProof = {
  commit: string
  digest: string
  recipe: string
  contract_sha256: string
  version: string
  playwright: string
  screens: BrowserScreen[]
}
export type Goal = Entry & {
  fields?: Field[]
  browser_contract?: string
  browser?: BrowserProof
  proposal?: { id: string; sha256: string; previewed: boolean }
  duo?: { designer: string; editor: string }
  design?: { title: string; intro: string; accent: string }
  editing?: { observation: string; accepted: boolean; draft_sha256: string }
  extra?: string[]
  build_image?: boolean
  image?: WebImage
  author: string
  require_review: boolean
  reviews?: Record<
    string,
    {
      id: string
      requirement: string
      reviewer: string
      created: string
      commit: string
      digest: string
      procedure: string
      observation: string
      verdict: string
      evidence: string
      goal: string
    }
  >
  prompt: string
  recipe: string
  requirements: string[]
  plan: string[] | null
  state: string
  reason?: string
  base: string
  sha: string
  deadline: string
  max_requests: number
  used: number
  artifact?: string
  digest?: string
  approval?: string
}
export type Check = { name: string; status: string; detail: string }
export type Job = Entry & {
  program?: Program
  last_fault?: string
  goal: string
  parent?: string
  depth: number
  kind: string
  label: string
  role: string
  state: string
  reason: string
  depends: string[]
  attempts: number
  worker?: string
  runner?: string
  fence: number
  until: string
  ready_at: string
  updated: string
  checks: Check[] | null
  evidence?: string
  sha?: string
}
export type Node = {
  browser_contract?: string
  worker_sha256?: string
  program?: Program
  native?: string
  id: string
  name: string
  role: string
  project?: string
  state: string
  last_seen: string
  version?: string
  expires: string
}
export type Runner = Entry & {
  native: boolean
  probe?: string
  probe_commit?: string
  probe_run?: number
  cleaned: boolean
  name: string
  node: string
  profile: string
  state: string
  ephemeral: boolean
  used: number
  cpu: number
  memory: number
  job?: string
  reason?: string
}
export type StagePlan = {
  action: 'install' | 'rollback' | 'remove'
  release_id: string
  digest: string
  current: string
  target: 'staging'
}
export type Deployment = Entry & {
  action: StagePlan['action']
  release_id: string
  prior_release: string
  previous: string
  approval_id: string
  digest: string
  evidence: string
}
export type Approval = {
  stage?: StagePlan
  id: string
  project: string
  goal: string
  operation: string
  target: string
  impact: string
  arguments_hash: string
  actor: string
  approved_by?: string
  status: string
  reason?: string
  expires: string
}
export type InstallProfile = {
  system: string
  catalog: string
  app_name: string
  repository: string
  tag: string
  digest: string
  archive_sha256: string
  user: number
  group: number
  protocol: string
  host_port: number
  container_port: number
  cpus: number
  memory_mb: number
  timezone: string
  health: string
}
export type Release = Entry & {
  install_profile?: InstallProfile
  image?: WebImage
  signature?: string
  evidence_digest: string
  forge_status: string
  forge_id?: number
  goal: string
  version: string
  sha: string
  digest: string
  artifact: string
  sbom: string
  evidence: string
  approval: string
}
export type Target = {
  id: string
  name: string
  profile: string
  state: string
  reason: string
  required: string[]
}
export type StudioEvent = {
  sequence: number
  project: string
  aggregate_id: string
  type: string
  occurred_at: string
  actor_ref: string
  payload: { message: string }
}
export type Health = {
  capacity?: import('./capacity').CapacitySample | null
  schema: number
  storage: number
  events: number
  pending: number
  forgejo: string
  postgres: string
  lab: boolean
  version: string
}
export type Ticket = Entry & {
  title: string
  body: string
  commit: string
  sync: string
  closed: boolean
  number: number
}
export type Studio = {
  dialogs: Record<
    string,
    {
      id: string
      project: string
      commit: string
      worker: string
      program: Program
      state: 'QUEUED' | 'LEASED' | 'RUNNING'
      expires: string
      until: string
    }
  >
  tickets: Record<string, Ticket>
  signing_key?: string
  deployments: Record<string, Deployment>
  projects: Record<string, Project>
  goals: Record<string, Goal>
  jobs: Record<string, Job>
  nodes: Record<string, Node>
  runners: Record<string, Runner>
  approvals: Record<string, Approval>
  releases: Record<string, Release>
  stopped: boolean
  pressure: { mode: string; reason: string }
}
export type RuntimeReport = {
  schema: string
  provider: string
  version: string
  platform: string
  digest: string
  observed: string
  hints: string[]
  snapshot?: { agents: number; issues: number; more: boolean; lab: boolean }
}
export type State = {
  local_programs?: Record<string, Program> | null
  examples?: { id: string; platform: string; file: string; size: number; sha256: string }[] | null
  local_workers: string[]
  worker_kit?: { worker_sha256: string; worker_version: string; certificate_sha256: string } | null
  image_available: boolean
  providers: { id: string; name: string; help: string }[]
  runtime_checks: Record<string, { report: RuntimeReport; received: string }> | null
  tools: { name: string; description: string; inputSchema: { required: string[] } }[]
  imports?: { id: string; name: string; kind: string; disabled: boolean }[] | null
  revision: number
  studio: Studio
  targets: Target[]
  starters: Starter[]
  forgejo: boolean
  lab: boolean
  now: string
  mfa_available: boolean
  version: string
}
export type Page =
  | 'start'
  | 'projecten'
  | 'doelen'
  | 'tests'
  | 'uitgaven'
  | 'runners'
  | 'integraties'
  | 'akkoorden'
  | 'logboek'
  | 'instellingen'
  | 'project'
export type Dialog = 'nieuw' | 'runner' | 'worker' | 'stop' | 'lezer' | 'mfa' | 'profielen' | 'controle'
export const byDate = <T extends { created: string }>(a: T, b: T) =>
  Date.parse(b.created) - Date.parse(a.created)
export const fmt = (d?: string) =>
  !d || d.startsWith('0001')
    ? 'Nog niet'
    : new Intl.DateTimeFormat('nl-NL', {
        timeZone: 'Europe/Amsterdam',
        day: '2-digit',
        month: 'short',
        hour: '2-digit',
        minute: '2-digit',
      }).format(new Date(d))
export const short = (s?: string) => s?.slice(0, 8) || '—'
export const title: Record<string, string> = {
  QUEUED: 'In wachtrij',
  LEASED: 'Toegewezen',
  RUNNING: 'Loopt',
  SUCCEEDED: 'Voltooid',
  FAILED: 'Mislukt',
  BLOCKED: 'Geblokkeerd',
  CANCELED: 'Gestopt',
  PENDING: 'In afwachting',
  APPROVED: 'Akkoord',
  DENIED: 'Geweigerd',
  REVOKED: 'Ingetrokken',
  EXPIRED: 'Verlopen',
  USED: 'Gebruikt',
  READY: 'Beschikbaar',
  BUSY: 'Bezig',
  OFFLINE: 'Offline',
  DRAINING: 'Loopt leeg',
  PAUSED: 'Gepauzeerd',
  PAIRING: 'Te koppelen',
  VERIFYING: 'Controle',
  REGISTERING: 'Registratie',
  DIVERGED: 'Git wijkt af',
  WAITING_REVIEW: 'Functieproef nodig',
  ACCEPTED: 'Aanvaard',
  REJECTED: 'Afgewezen',
  WAITING_APPROVAL: 'Akkoord nodig',
  RATE_LIMITED: 'Tijdelijke limiet',
  QUOTA_EXHAUSTED: 'Quotum opgebruikt',
  POLICY_BLOCKED: 'Beleidsgrens',
  COST_UNVERIFIED: 'Kosten onbekend',
  AUTH_REQUIRED: 'Aanmelding vereist',
  TEST_FAILED: 'Test mislukt',
  NETWORK: 'Verbinding verbroken',
  WAITING_QUOTA: 'Wacht op quotum',
  WAITING_CHILD: 'Wacht op deeltaak',
  SYNCED: 'Gesynchroniseerd',
  LOCAL: 'Lokale Git',
  EXPERIMENTAL: 'Experimenteel',
  EXTERNAL_REQUIRED: 'Externe test nodig',
  PASS: 'Bevestigd',
  FAIL: 'Afgekeurd',
  SKIP: 'Overgeslagen',
  maker: 'Ontwerper',
  audit: 'Controleur',
  ci: 'Bouw',
  taken: 'Takenlijst',
  teller: 'Teller',
  register: 'Formulier en lijst',
  tekst: 'Tekst',
  aantal: 'Aantal',
  bedrag: 'Bedrag in euro',
  datum: 'Datum',
  keuze: 'Ja of nee',
  pagina: 'Informatiepagina',
  bestaand: 'Eigen bron',
  owner: 'Beheerder',
  viewer: 'Lezer',
  reviewer: 'Beoordelaar',
}
export const label = (s: string) => title[s] ?? s
export async function sha256(data: ArrayBuffer) {
  return Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', data)), (byte) =>
    byte.toString(16).padStart(2, '0'),
  ).join('')
}
export function href(id: string) {
  return '/v1/artifacts/' + id + '/download'
}
export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
  ) {
    super(message)
  }
}
let csrf = ''
export function setUser(user?: User) {
  csrf = user?.csrf ?? ''
}
export async function api<T = Record<string, string>>(
  path: string,
  data?: unknown,
  signal?: AbortSignal,
): Promise<T> {
  let res: Response
  try {
    res = await fetch('/v1/' + path, {
      method: data === undefined ? 'GET' : 'POST',
      body: data === undefined ? undefined : JSON.stringify(data),
      headers: {
        'Content-Type': 'application/json',
        'X-LDS-CSRF': csrf,
        'Idempotency-Key': crypto.randomUUID(),
      },
      signal,
      credentials: 'same-origin',
      cache: 'no-store',
    })
  } catch (e) {
    if (signal?.aborted) throw e
    throw new ApiError('Geen verbinding met Studio. Controleer de verbinding en probeer het opnieuw.', 0)
  }
  if (!res.ok) {
    const msg = await res.json().catch(() => ({}))
    throw new ApiError(msg.error ?? 'De aanvraag kon niet worden verwerkt.', res.status)
  }
  return res.json()
}
export interface Work {
  state: State
  user: User
  owner: boolean
  events: StudioEvent[]
  health: Health | null
  healthError: boolean
  retryHealth: () => void
  selection: string
  page: Page
  go: (page: Page, id?: string) => void
  open: (name: Dialog, id?: string) => void
  act: (fn: () => Promise<void>, success?: string) => Promise<boolean>
  busy: boolean
  refresh: () => Promise<void>
}
