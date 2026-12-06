import type { TypesLearnedRoute as LearnedRoute } from '@/api'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'cheval-ui'

type LearnedRouteTableShape = { routes: LearnedRoute[] }

export function LearnedRouteTable({ routes }: LearnedRouteTableShape) {
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>Prefix</TableHead>
          <TableHead>Next Hop</TableHead>
          <TableHead priority={2}>Interface</TableHead>
          <TableHead priority={3}>Metric</TableHead>
          <TableHead priority={3}>Distance</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {routes.map((r, i) => (
          <TableRow key={i}>
            <TableCell data-title className="font-mono">{r.prefix}</TableCell>
            <TableCell className="font-mono text-muted-foreground">{r.nexthop ?? '-'}</TableCell>
            <TableCell className="font-mono text-muted-foreground">{r.interface ?? '-'}</TableCell>
            <TableCell className="font-mono">{r.metric ?? '-'}</TableCell>
            <TableCell className="font-mono">{r.distance ?? '-'}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}
