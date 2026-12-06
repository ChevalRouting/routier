import type { TypesFlow as Flow } from '@/api'
import { EmptyState, fmtBytes, Pagination, SearchInput, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow, usePagination } from 'cheval-ui'
import { endpoint, protocolName } from './flowFormat'

type FlowRecentTableShape = {
  flows: Flow[]
  address: string
  onAddressChange: (address: string) => void
  ifaceLabel: (device: string) => string
}

export function FlowRecentTable({ flows, address, onAddressChange, ifaceLabel }: FlowRecentTableShape) {
  const { page, setPage, totalPages, pageItems, total, pageSize } = usePagination(flows, 25)

  return (
    <TableGroup
      title="Recent Flows"
      header={<SearchInput placeholder="Filter by Address…" aria-label="Filter by address" value={address} onChange={(e) => onAddressChange(e.target.value.trim())} onClear={() => onAddressChange('')} className="w-56 max-w-full" inputClassName="font-mono" />}
    >
      {flows.length === 0 ? (
        <EmptyState title={address ? 'No Results' : 'No Flows'} />
      ) : (
        <>
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Source</TableHead>
                <TableHead>Destination</TableHead>
                <TableHead>Protocol</TableHead>
                <TableHead priority={3}>Interfaces</TableHead>
                <TableHead className="text-right">Bytes</TableHead>
                <TableHead className="text-right" priority={2}>Packets</TableHead>
                <TableHead priority={2}>Last Seen</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {pageItems.map((f) => (
                <TableRow key={f.id}>
                  <TableCell className="font-mono text-xs break-all">{endpoint(f.src, f.src_port, f.proto)}</TableCell>
                  <TableCell className="font-mono text-xs break-all">{endpoint(f.dst, f.dst_port, f.proto)}</TableCell>
                  <TableCell className="text-xs">{protocolName(f.proto)}</TableCell>
                  <TableCell className="font-mono text-xs">{ifaceLabel(f.in_if)} → {f.out_if ? ifaceLabel(f.out_if) : 'local'}</TableCell>
                  <TableCell className="text-right tabular-nums">{fmtBytes(f.bytes)}</TableCell>
                  <TableCell className="text-right tabular-nums">{f.packets.toLocaleString()}</TableCell>
                  <TableCell className="font-mono text-xs">{new Date(f.end * 1000).toLocaleTimeString()}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
          <Pagination page={page} totalPages={totalPages} total={total} pageSize={pageSize} onPage={setPage} unit="flows" />
        </>
      )}
    </TableGroup>
  )
}
