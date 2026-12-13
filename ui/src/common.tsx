import { useLayoutEffect, type KeyboardEvent, useId, useRef, useState, type ReactNode } from 'react'
import {
  Check,
  ChevronRight,
  Copy,
  FolderGit2,
  GitCommitHorizontal,
  Info,
  LoaderCircle,
  Plus,
  ShieldCheck,
  X,
  type LucideIcon,
} from 'lucide-react'
import { label, short, type Project, type Work } from './model'
export function Badge({ state }: { state: string }) {
  const tone = ['PASS', 'SYNCED', 'READY', 'SUCCEEDED', 'USED', 'APPROVED', 'ACCEPTED'].includes(state)
    ? 'green'
    : ['FAILED', 'FAIL', 'DENIED', 'REJECTED', 'DIVERGED'].includes(state)
      ? 'red'
      : [
            'BLOCKED',
            'WAITING_QUOTA',
            'WAITING_APPROVAL',
            'WAITING_REVIEW',
            'DRAINING',
            'PAUSED',
            'EXPERIMENTAL',
            'EXTERNAL_REQUIRED',
            'PENDING',
          ].includes(state)
        ? 'amber'
        : ['BUSY', 'RUNNING', 'VERIFYING', 'LEASED'].includes(state)
          ? 'blue'
          : 'grey'
  return (
    <span className={'badge ' + tone}>
      <i />
      {label(state)}
    </span>
  )
}
export function Glyph({ name }: { name: string }) {
  let hash = 0
  for (const c of name) hash += c.charCodeAt(0)
  return (
    <span className={'glyph color' + (hash % 5)}>{name.trim().slice(0, 2).toLocaleUpperCase('nl')}</span>
  )
}
export function Header({
  title,
  sub,
  action,
  kicker,
}: {
  title: string
  sub?: ReactNode
  action?: ReactNode
  kicker?: ReactNode
}) {
  return (
    <header className="pageTitle">
      <div>
        {kicker && <div className="eyebrow">{kicker}</div>}
        <h1>{title}</h1>
        {sub && <p>{sub}</p>}
      </div>
      <div className="actions">{action}</div>
    </header>
  )
}
export function Empty({
  icon: Icon = FolderGit2,
  title,
  children,
  action,
}: {
  icon?: LucideIcon
  title: string
  children?: ReactNode
  action?: ReactNode
}) {
  return (
    <div className="empty">
      <div className="emptyIcon">
        <Icon size={24} />
      </div>
      <h2>{title}</h2>
      {children && <p>{children}</p>}
      {action}
    </div>
  )
}
export function Panel({
  title,
  action,
  children,
  className = '',
}: {
  title?: ReactNode
  action?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <section className={'panel ' + className}>
      {title && (
        <div className="panelTitle">
          <h2>{title}</h2>
          {action}
        </div>
      )}
      {children}
    </section>
  )
}
export function Note({ children, kind = 'info' }: { children: ReactNode; kind?: string }) {
  return (
    <div className={'note ' + kind}>
      <Info size={16} />
      <div>{children}</div>
    </div>
  )
}
export function Commit({ sha }: { sha: string }) {
  return (
    <span className="commit" title={sha}>
      <GitCommitHorizontal size={15} />
      {short(sha)}
    </span>
  )
}
export function CopyText({ text, label: desc = 'Kopieer' }: { text: string; label?: string }) {
  const [done, setDone] = useState(false)
  return (
    <button
      type="button"
      className="icon"
      title={done ? 'Gekopieerd' : desc}
      aria-label={desc}
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(text)
          setDone(true)
          setTimeout(() => setDone(false), 1400)
        } catch {
          setDone(false)
        }
      }}
    >
      {done ? <Check size={16} /> : <Copy size={16} />}
    </button>
  )
}
// Houd Tab en Shift+Tab in het actieve venster, ook als opties veranderen.
export function focusLoop(e: KeyboardEvent<HTMLElement>) {
  if (e.key !== 'Tab' || e.defaultPrevented) return
  const items = Array.from(
    e.currentTarget.querySelectorAll<HTMLElement>(
      'a[href],button,input,textarea,select,summary,[tabindex]',
    ),
  ).filter(
    (item) =>
      item.tabIndex >= 0 &&
      !item.matches(':disabled') &&
      item.getClientRects().length &&
      getComputedStyle(item).visibility === 'visible',
  )
  const first = items[0],
    last = items.at(-1)
  if (first && last && (e.shiftKey ? document.activeElement === first : document.activeElement === last)) {
    e.preventDefault()
    ;(e.shiftKey ? last : first).focus()
  }
}
export function Modal({
  title,
  subtitle,
  children,
  close,
}: {
  title: string
  subtitle?: string
  children: ReactNode
  close: () => void
}) {
  const heading = useId()
  const ref = useRef<HTMLDialogElement>(null)
  useLayoutEffect(() => {
    const el = ref.current!
    const trigger = document.activeElement
    el.showModal()
    return () => {
      el.close()
      if (trigger instanceof HTMLElement && trigger.isConnected) trigger.focus({ preventScroll: true })
    }
  }, [])
  return (
    <dialog
      ref={ref}
      onKeyDown={focusLoop}
      aria-labelledby={heading}
      onCancel={(e) => {
        e.preventDefault()
        close()
      }}
    >
      <div className="dialogHead">
        <div>
          <h2 id={heading}>{title}</h2>
          {subtitle && <p>{subtitle}</p>}
        </div>
        <button type="button" aria-label="Sluiten" className="icon" onClick={close}>
          <X size={19} />
        </button>
      </div>
      {children}
    </dialog>
  )
}
export function Submit({
  busy,
  children,
  disabled = false,
  danger = false,
}: {
  busy: boolean
  children: ReactNode
  disabled?: boolean
  danger?: boolean
}) {
  return (
    <button type="submit" className={danger ? 'danger' : 'primary'} disabled={busy || disabled}>
      {busy && <LoaderCircle className="spin" size={16} />}
      {children}
    </button>
  )
}
export function NewProject({ w }: { w: Work }) {
  return w.owner ? (
    <button className="primary" onClick={() => w.open('nieuw')}>
      <Plus size={17} />
      Nieuw project
    </button>
  ) : null
}
export function ProjectLink({ p, w }: { p: Project; w: Work }) {
  return (
    <button className="projectLink" onClick={() => w.go('project', p.id)}>
      <Glyph name={p.name} />
      <span>
        <b>{p.name}</b>
        <small>{w.state.targets.find((t) => t.id === p.target)?.name}</small>
      </span>
      <ChevronRight size={16} />
    </button>
  )
}
export function Brand() {
  return (
    <div className="brand">
      <img src="/favicon.svg" width="36" height="36" alt="" />
      <div>
        <b>Leon</b>
        <span>Development Studio</span>
      </div>
    </div>
  )
}
export function Trust() {
  return (
    <div className="trust">
      <ShieldCheck size={17} />
      Lokale werkplaats
      <span className="dot" />
      TLS
    </div>
  )
}
