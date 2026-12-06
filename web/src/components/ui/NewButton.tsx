import { Button } from 'cheval-ui'
import { Plus } from 'lucide-react'

interface NewButtonProps {
  label: string
  compact?: boolean
  disabled?: boolean
  onClick: () => void
}

export function NewButton({ label, compact = false, disabled, onClick }: NewButtonProps) {
  if (compact) {
    return (
      <Button variant="ghost" size="icon" aria-label={label} title={label} onClick={onClick} disabled={disabled}>
        <Plus className="h-6 w-6 text-primary" aria-hidden="true" />
      </Button>
    )
  }
  return (
    <Button variant="suggested" onClick={onClick} disabled={disabled}>
      <Plus className="h-4 w-4" aria-hidden="true" />{label}
    </Button>
  )
}
