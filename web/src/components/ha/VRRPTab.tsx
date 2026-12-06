import { VRRPInstance } from '@/components/ha/types'
import { Badge } from 'cheval-ui'

type VRRPSummaryShape = { v: VRRPInstance }

export interface Row {
  v: VRRPInstance
}

export function emptyInstance(iface: string): VRRPInstance {
  return { name: '', id: 0, interface: iface, vips: [], priority: 100, password: '' }
}

export function VRRPSummary({ v }: VRRPSummaryShape) {
  return (
    <div className="flex min-w-0 flex-1 flex-wrap items-center gap-x-3 gap-y-1">
      <span className="min-w-0 truncate text-sm font-medium">{v.name || `VRID ${v.id}`}</span>
      <span className="font-mono text-xs text-muted-foreground">{v.interface}</span>
      <span className="text-xs text-muted-foreground">VRID {v.id} · prio {v.priority}</span>
      {(v.vips ?? []).map((vip) => <Badge key={vip} variant="neutral" className="font-mono">{vip}</Badge>)}
      {v.friend && <span className="text-xs text-muted-foreground">from {v.friend}</span>}
    </div>
  )
}

export { VRRPBody } from './VRRPTabParts/VRRPBody'
export { VRRPTab } from './VRRPTabParts/VRRPTab'
