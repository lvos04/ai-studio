import { fmt } from './model'
import { Panel } from './common'
export type CapacitySample = {
  measured_at: string
  cpu_percent: number
  cpu_milli: number
  memory_free_mib: number
  memory_limit_mib: number
  disk_free_mib: number
  external: 'OK' | 'ALARM' | 'UNKNOWN' | 'UNCONFIGURED'
  mode: 'NORMAL' | 'DRAIN' | 'STOP'
  valid: boolean
  reason?: string
}

const mode = { NORMAL: 'Taken toegestaan', DRAIN: 'Zwaar werk wacht', STOP: 'Nieuwe taken wachten' }
const health = {
  UNKNOWN: 'Geen recente meting',
  OK: 'In orde',
  ALARM: 'Alarm',
  UNCONFIGURED: 'Niet gekoppeld',
}
function number(n: number) {
  return n.toLocaleString('nl-NL', { maximumFractionDigits: 1 })
}

export function CapacityPanel({ sample: s }: { sample: CapacitySample }) {
  return (
    <Panel className="capacityPanel" title="Beheercontainer">
      <div className="resource" role="status">
        <b>{mode[s.mode]}</b>
        {s.reason && <p>{s.reason}</p>}
        <small>Extern gezondheidssignaal · {health[s.external]}</small>
      </div>
      {s.valid && (
        <>
          <div className="facts">
            <div>
              <span>CPU-belasting</span>
              <b>{s.cpu_percent}%</b>
            </div>
            <div>
              <span>CPU-limiet</span>
              <b>{number(s.cpu_milli / 1000)} vCPU</b>
            </div>
            <div>
              <span>Geheugen vrij</span>
              <b>{number(s.memory_free_mib)} MiB</b>
            </div>
            <div>
              <span>Geheugenlimiet</span>
              <b>{number(s.memory_limit_mib)} MiB</b>
            </div>
            <div>
              <span>Volume vrij</span>
              <b>{number(s.disk_free_mib / 1024)} GiB</b>
            </div>
            <div>
              <span>Gemeten op</span>
              <b>{fmt(s.measured_at)}</b>
            </div>
          </div>
          <p className="usage-help">
            Deze metingen gelden voor de beheercontainer en het gegevensvolume. De status van andere
            diensten is alleen bekend via een afzonderlijk signaal.
          </p>
        </>
      )}
    </Panel>
  )
}
