import type { BGPSession } from '@/components/routing/overview/bgpPeers'
import { type SortDirection, StateChip, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { useState } from 'react'

type BGPSessionTableShape = {
  sessions: BGPSession[]
  showInterface: boolean
  onSelect: (address: string) => void
}

function stateOrder(session: BGPSession): number {
  return session.status?.state === 'Established' ? 0 : 1
}

function compareSessions(a: BGPSession, b: BGPSession): number {
  const d = stateOrder(a) - stateOrder(b)
  return d !== 0 ? d : a.neighbor.remote_asn - b.neighbor.remote_asn
}

type SortKey = 'neighbor' | 'state'

function sortSessions(sessions: BGPSession[], key: SortKey | null, descending: boolean): BGPSession[] {
  const list = [...sessions]
  if (key === null) return list.sort(compareSessions)
  const order = (a: BGPSession, b: BGPSession) => key === 'neighbor'
    ? a.neighbor.address.localeCompare(b.neighbor.address, undefined, { numeric: true })
    : (a.status?.state ?? '').localeCompare(b.status?.state ?? '')
  return list.sort((a, b) => descending ? order(b, a) : order(a, b))
}

export function BGPSessionTable({ sessions, showInterface, onSelect }: BGPSessionTableShape) {
  const [sortKey, setSortKey] = useState<SortKey | null>(null)
  const [descending, setDescending] = useState(false)

  const toggleSort = (key: SortKey) => {
    if (sortKey === key) setDescending((d) => !d)
    else { setSortKey(key); setDescending(false) }
  }

  const sortOf = (key: SortKey): SortDirection => sortKey !== key ? 'none' : descending ? 'descending' : 'ascending'

  return (
    <Table className="md:table-fixed">
      <TableHeader>
        <TableRow>
          <TableHead className="md:w-[30%]" sort={sortOf('neighbor')} onSort={() => toggleSort('neighbor')}>Neighbor</TableHead>
          {showInterface && <TableHead className="md:w-[14%]" priority={3}>Interface</TableHead>}
          <TableHead className="md:w-[14%]">Remote AS</TableHead>
          <TableHead className="md:w-[18%]" sort={sortOf('state')} onSort={() => toggleSort('state')}>State</TableHead>
          <TableHead className="md:w-[14%]" priority={2}>Uptime</TableHead>
          <TableHead className="text-right" priority={2}>Prefixes</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {sortSessions(sessions, sortKey, descending).map(({ neighbor, iface, status }) => (
          <TableRow key={neighbor.address} openLabel={neighbor.address} onClick={() => onSelect(neighbor.address)}>
            <TableCell data-title>
              <div className="font-mono text-xs break-all">{neighbor.address}</div>
              {neighbor.description && <div className="text-xs text-muted-foreground mt-0.5">{neighbor.description}</div>}
            </TableCell>
            {showInterface && <TableCell className="font-mono text-xs text-muted-foreground">{iface ?? '-'}</TableCell>}
            <TableCell className="font-mono text-xs">AS{neighbor.remote_asn}</TableCell>
            <TableCell>{status ? <StateChip state={status.state} /> : '-'}</TableCell>
            <TableCell className="font-mono text-xs text-muted-foreground">{status?.uptime || '-'}</TableCell>
            <TableCell className="text-right font-mono text-xs">{status?.prefixes ?? '-'}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
