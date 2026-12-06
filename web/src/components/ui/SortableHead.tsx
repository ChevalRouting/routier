import { TableHead } from 'cheval-ui'

interface SortableHeadProps {
  label: string
  active: boolean
  direction: 'asc' | 'desc'
  onSort: () => void
  className?: string
  priority?: number
}

export function SortableHead({ label, active, direction, onSort, className, priority }: SortableHeadProps) {
  const sort = !active ? 'none' : direction === 'asc' ? 'ascending' : 'descending'
  return <TableHead className={className} sort={sort} onSort={onSort} priority={priority}>{label}</TableHead>
}
