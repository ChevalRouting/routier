import type { TypesKernelRoute as KernelRoute } from '@/api'
import { api } from '@/lib/client'
import { protoColor } from '@/lib/palette'
import '@xyflow/react/dist/style.css'
import { cn, EmptyState, Pagination, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { RouteOff } from 'lucide-react'
import { useEffect, useState } from 'react'
import { PROTO_FILTER } from './graph'

type KernelRouteTableShape2 = { proto: string }

type KernelRouteTableShape = { routes: KernelRoute[]; total: number }

export const ROUTE_PAGE_SIZE = 100

export function KernelRouteTable({ proto }: KernelRouteTableShape2) {
  const [page, setPage] = useState(0)
  const [data, setData] = useState<KernelRouteTableShape>({ routes: [], total: 0 })
  const [loading, setLoading] = useState(true)
  const protoParam = (PROTO_FILTER[proto] ?? []).join(',')

  useEffect(() => { setPage(0) }, [protoParam])
  useEffect(() => {
    let cancelled = false
    setLoading(true)
    api.apiRoutingRoutesGet({ proto: protoParam || undefined, limit: ROUTE_PAGE_SIZE, offset: page * ROUTE_PAGE_SIZE })
      .then((d) => { if (!cancelled) setData({ routes: d.routes ?? [], total: d.total ?? 0 }) })
      .catch(() => { if (!cancelled) setData({ routes: [], total: 0 }) })
      .finally(() => { if (!cancelled) setLoading(false) })
    return () => { cancelled = true }
  }, [protoParam, page])

  const { routes, total } = data
  const totalPages = Math.max(1, Math.ceil(total / ROUTE_PAGE_SIZE))

  if (!loading && total === 0) {
    return <EmptyState icon={<RouteOff />} title="No Kernel Routes" />
  }

  return (
    <div className="space-y-2">
      <Table className={cn('transition-opacity', loading && 'opacity-50')}>
        <TableHeader>
          <TableRow>
            <TableHead>Destination</TableHead>
            <TableHead>Gateway</TableHead>
            <TableHead priority={2}>Dev</TableHead>
            <TableHead priority={2}>Protocol</TableHead>
            <TableHead priority={3}>Metric</TableHead>
            <TableHead priority={3}>Family</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {routes.map((r, i) => (
            <TableRow key={i}>
              <TableCell data-title className="font-mono">{r.dst}</TableCell>
              <TableCell className="font-mono text-muted-foreground">{r.gateway || '-'}</TableCell>
              <TableCell className="font-mono text-muted-foreground">{r.dev || '-'}</TableCell>
              <TableCell>
                <span className="inline-flex items-center gap-1.5">
                  <span className="h-2 w-2 rounded-full" style={{ background: protoColor(r.protocol) }} aria-hidden="true" />
                  {r.protocol}
                </span>
              </TableCell>
              <TableCell className="font-mono">{r.metric || '-'}</TableCell>
              <TableCell className="text-muted-foreground">{r.family}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      {totalPages > 1 ? (
        <Pagination page={page} totalPages={totalPages} total={total} pageSize={ROUTE_PAGE_SIZE} onPage={setPage} unit="routes" />
      ) : (
        <p className="px-4 text-xs text-muted-foreground">{total.toLocaleString()} route{total !== 1 ? 's' : ''}</p>
      )}
    </div>
  )
}
