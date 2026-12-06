import { RowActions } from 'cheval-ui'
import { Trash2 } from 'lucide-react'

type RowMenuShape = {
  label: string
  removeLabel: string
  onRemove: () => void
  className?: string
}

export function RowMenu({ label, removeLabel, onRemove, className }: RowMenuShape) {
  return (
    <RowActions label={label} className={className} sections={[[{ key: 'remove', label: removeLabel, icon: Trash2, destructive: true, onSelect: onRemove }]]} />
  )
}
