import { TextAreaRow } from 'cheval-ui'
import type { ReactNode } from 'react'

type PemFieldShape = {
  id: string
  label: string
  value: string
  placeholder: string
  help?: ReactNode
  onChange: (value: string) => void
}

export function PemField({ id, label, value, placeholder, help, onChange }: PemFieldShape) {
  return (
    <TextAreaRow
      id={id}
      title={label}
      value={value}
      rows={5}
      spellCheck={false}
      placeholder={placeholder}
      help={help}
      mono
      onChange={(event) => onChange(event.target.value)}
    />
  )
}
