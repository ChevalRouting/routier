import { ChoiceRow } from 'cheval-ui'

interface SelectRowProps {
  title: string
  subtitle?: string
  value?: string
  onChange: (value: string | undefined) => void
  options: string[]
  noneLabel?: string
  placeholder?: string
}

export function SelectRow({ title, subtitle, value, onChange, options, noneLabel, placeholder }: SelectRowProps) {
  const empty = noneLabel ? { value: '', label: noneLabel } : { value: '', label: placeholder ?? '', disabled: true }
  const choices = [...(noneLabel || !value ? [empty] : []), ...options.map((option) => ({ value: option, label: option }))]
  return <ChoiceRow title={title} help={subtitle} value={value ?? ''} choices={choices} onChange={(next) => onChange(next || undefined)} />
}
