import { Plus, Trash2 } from 'lucide-react'
import type { Field } from './model'
import { label } from './model'

export function fieldError(fields: Field[]) {
  const used = new Set<string>()
  for (const [index, field] of fields.entries()) {
    if (
      !/^[\p{L}\p{N}][\p{L}\p{M}\p{N} ()+.,\/-]{0,31}$/u.test(field.label) ||
      field.label.trim() !== field.label ||
      field.label.includes('  ') ||
      new TextEncoder().encode(field.label).length > 80
    )
      return (
        'Geef veld ' +
        (index + 1) +
        ' een korte naam. Begin met een letter of cijfer en vermijd dubbele spaties.'
      )
    const name = field.label.toLocaleLowerCase('nl')
    if (used.has(name)) return 'Geef elk veld een andere naam.'
    used.add(name)
  }
  return ''
}

export function FormFields({
  fields,
  change,
  error,
}: {
  fields: Field[]
  change: (values: Field[]) => void
  error: string
}) {
  const set = (i: number, values: Partial<Field>) =>
    change(fields.map((f, n) => (n === i ? { ...f, ...values } : f)))
  return (
    <fieldset className="formFields">
      <legend>Velden in je app</legend>
      <p className="fine">
        De eerste kolom is de naam van een regel. Je lijst krijgt een zoekfunctie en telt aantallen,
        bedragen en vinkjes op.
      </p>
      {fields.map((f, i) => (
        <div className="formLine" key={i}>
          <input
            required
            value={f.label}
            maxLength={32}
            placeholder="Veldnaam"
            aria-label={'Naam van veld ' + (i + 1)}
            onChange={(e) => set(i, { label: e.target.value })}
          />
          <select
            value={f.kind}
            disabled={i === 0}
            aria-label={'Soort veld ' + (i + 1)}
            onChange={(e) => set(i, { kind: e.target.value })}
          >
            {['tekst', 'aantal', 'bedrag', 'datum', 'keuze'].map((k) => (
              <option key={k} value={k}>
                {k === 'bedrag' ? 'Bedrag (€)' : label(k)}
              </option>
            ))}
          </select>
          <button
            type="button"
            className="icon"
            aria-label={'Veld ' + (i + 1) + ' verwijderen'}
            disabled={i === 0 || fields.length <= 2}
            onClick={() => change(fields.filter((_, n) => n !== i))}
          >
            <Trash2 size={16} />
          </button>
        </div>
      ))}
      <div className="pair">
        <button
          type="button"
          className="ghost"
          disabled={fields.length >= 6}
          onClick={() => change([...fields, { kind: 'tekst', label: '' }])}
        >
          <Plus size={15} /> Veld toevoegen
        </button>
        <span className="muted">{fields.length} van 6</span>
      </div>
      {error && (
        <p role="alert" className="error">
          {error}
        </p>
      )}
      <p className="fine">
        De lijst bewaart invoer in het geopende venster. Met een tekstkopie kun je de regels later
        terugzetten.
      </p>
    </fieldset>
  )
}
