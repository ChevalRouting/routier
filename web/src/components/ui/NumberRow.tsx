import { IntegerEntryRow } from 'cheval-ui'

interface NumberRowProps {
  title: string
  subtitle?: string
  value?: number
  onChange: (value: number | undefined) => void
  placeholder?: string
  min?: number
  max?: number
}

export function NumberRow({ title, subtitle, value, onChange, placeholder, min = 0, max }: NumberRowProps) {
  return (
    <IntegerEntryRow
      optional
      title={title}
      help={subtitle}
      value={value || null}
      onValueChange={(next) => onChange(next ?? undefined)}
      placeholder={placeholder}
      min={min}
      max={max}
    />
  )
}
