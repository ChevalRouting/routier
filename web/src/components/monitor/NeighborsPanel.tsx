import type { TypesNeighbor as Neighbor } from '@/api'
import { EmptyState, Pagination, StateChip, usePagination, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow } from 'cheval-ui'

type NeighborTableShape = { label: string; rows: Neighbor[] }

export function NeighborTable({ label, rows }: NeighborTableShape) {
  const { page, setPage, totalPages, pageItems, total, pageSize } = usePagination(rows, 25)
  return (
    <TableGroup title={label}>
      {rows.length === 0
        ? <EmptyState title="No Neighbors" />
        : (
          <>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Address</TableHead>
                  <TableHead>Interface</TableHead>
                  <TableHead priority={2}>MAC / Link-layer</TableHead>
                  <TableHead>State</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {pageItems.map((n, i) => (
                  <TableRow key={`${n.dst}-${n.dev}-${i}`}>
                    <TableCell data-title className="font-mono text-xs">{n.dst}</TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">{n.dev}</TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">{n.lladdr ?? '-'}</TableCell>
                    <TableCell><StateChip state={n.state} /></TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            <Pagination page={page} totalPages={totalPages} total={total} pageSize={pageSize} onPage={setPage} unit="entries" />
          </>
        )}
    </TableGroup>
  )
}

export { LLDPTable } from './NeighborsPanelParts/LLDPTable'
export { NeighborsPanel } from './NeighborsPanelParts/NeighborsPanel'
