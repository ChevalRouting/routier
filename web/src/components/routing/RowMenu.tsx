import { cn, MenuButton } from 'cheval-ui'
import { MoreHorizontal, Trash2 } from 'lucide-react'

type RowMenuShape = {
  label: string
  removeLabel: string
  onRemove: () => void
  className?: string
}

export function RowMenu({ label, removeLabel, onRemove, className }: RowMenuShape) {
  return (
    <MenuButton
      label={label}
      align="end"
      sections={[[{ key: 'remove', label: removeLabel, icon: Trash2, destructive: true, onSelect: onRemove }]]}
      className={cn('h-[var(--control-height)] w-[var(--control-height)] shrink-0 text-muted-foreground', className)}
    >
      <MoreHorizontal className="h-4 w-4" aria-hidden="true" />
    </MenuButton>
  )
}
