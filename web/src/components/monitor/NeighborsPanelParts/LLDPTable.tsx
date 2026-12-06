import type { TypesLLDPNeighbor as LLDPNeighbor } from '@/api'
import { EmptyState, Pagination, StateChip, usePagination, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow } from 'cheval-ui'

type LLDPTableShape = { label: string; rows: LLDPNeighbor[] }

export function LLDPTable({ label, rows }: LLDPTableShape) {
  const { page, setPage, totalPages, pageItems, total, pageSize } = usePagination(rows, 25)
  return (
    <TableGroup title={label}>
      {rows.length === 0
        ? <EmptyState title="No Link-Layer Neighbors" message="Enable LLDP under General › Monitoring" />
        : (
          <>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Interface</TableHead>
                  <TableHead>Protocol</TableHead>
                  <TableHead>Chassis</TableHead>
                  <TableHead priority={2}>Remote port</TableHead>
                  <TableHead priority={2}>Mgmt IP</TableHead>
                  <TableHead priority={3}>VLAN</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {pageItems.map((n, i) => (
                  <TableRow key={`${n.local_iface}-${n.chassis_id}-${i}`}>
                    <TableCell className="font-mono text-xs">{n.local_iface}</TableCell>
                    <TableCell><StateChip state={n.protocol} /></TableCell>
                    <TableCell data-title className="text-xs">
                      <div className="font-medium">{n.chassis_name || n.chassis_id || '-'}</div>
                      {n.sys_descr && <div className="text-muted-foreground truncate max-w-xs">{n.sys_descr}</div>}
                    </TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">{n.port_id || n.port_descr || '-'}</TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">{n.mgmt_ip || '-'}</TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">{n.vlan || '-'}</TableCell>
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
