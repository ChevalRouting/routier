import { useNavigate } from 'react-router-dom'
import { StatusChip, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'cheval-ui'
import type { TypesSwitchStatus as SwitchStatus } from '@/api'
import type { SwitchDefinitions } from '@/lib/switches'
import { switchHealth } from './switchStatus'

type SwitchesTableShape = { definitions: SwitchDefinitions; statuses: SwitchStatus[] }

export function SwitchesTable({ definitions, statuses }: SwitchesTableShape) {
  const byName = new Map(statuses.map((status) => [status.name, status]))
  const names = [...new Set([...Object.keys(definitions), ...byName.keys()])].sort()
  const navigate = useNavigate()

  const handleOpen = (name: string) => navigate(`/switches/${encodeURIComponent(name)}`)

  return (
    <Table inset>
      <TableHeader>
        <TableRow>
          <TableHead>Switch</TableHead>
          <TableHead>Status</TableHead>
          <TableHead priority={2}>Model</TableHead>
          <TableHead priority={3}>Uplink</TableHead>
          <TableHead priority={4}>Last Read</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {names.map((name) => {
          const status = byName.get(name)
          const definition = definitions[name]
          const health = definition ? switchHealth(status) : { intent: 'warning' as const, label: 'removed in draft' }
          return (
            <TableRow key={name} openLabel={name} onClick={() => handleOpen(name)}>
              <TableCell data-title>
                <div className="font-medium">{name}</div>
                <div className="font-mono text-xs text-muted-foreground">{definition?.host ?? status?.host}</div>
              </TableCell>
              <TableCell><StatusChip intent={health.intent} label={health.label} /></TableCell>
              <TableCell>{status?.model.name ?? definition?.model}</TableCell>
              <TableCell className="font-mono">{definition?.interface ?? status?.interface} {definition?.uplink ?? status?.uplink}</TableCell>
              <TableCell className="text-muted-foreground">{status?.read_at ? new Date(status.read_at * 1000).toLocaleString() : '-'}</TableCell>
            </TableRow>
          )
        })}
      </TableBody>
    </Table>
  )
}
