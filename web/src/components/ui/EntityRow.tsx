import { cn, Row } from 'cheval-ui'
import { Trash2 } from 'lucide-react'

interface EntityRowProps {
  title?: React.ReactNode
  placeholder?: string
  mono?: boolean
  children?: React.ReactNode
  onOpen: () => void
  onRemove?: () => void
  removeLabel?: string
}

export function EntityRow({ title, placeholder = 'Unnamed', mono = true, children, onOpen, onRemove, removeLabel = 'Remove' }: EntityRowProps) {
  const menu = onRemove ? [[{ key: 'remove', label: removeLabel, icon: Trash2, destructive: true, onSelect: onRemove }]] : undefined
  return (
    <Row
      title={title ? <span className={cn(mono && 'font-mono')}>{title}</span> : <span className="text-muted-foreground">{placeholder}</span>}
      onClick={onOpen}
      menu={menu}
    >
      {children}
    </Row>
  )
}
