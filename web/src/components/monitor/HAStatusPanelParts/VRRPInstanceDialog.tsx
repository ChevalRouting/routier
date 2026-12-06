import type { TypesVRRPInstanceStatus as VRRPInstanceStatus } from '@/api'
import { Badge, DetailRow, DetailSection, Dialog, StateChip } from 'cheval-ui'

type VRRPInstanceDialogShape = { inst: VRRPInstanceStatus | null; onClose: () => void }

export function vrrpInstanceKey(inst: VRRPInstanceStatus): string {
  return `VI_${inst.interface}_${inst.id}`
}

export function VRRPInstanceDialog({ inst, onClose }: VRRPInstanceDialogShape) {
  return (
    <Dialog open={inst !== null} onClose={onClose} title={inst ? inst.name || vrrpInstanceKey(inst) : 'VRRP Instance'}>
      {inst && (
        <>
          <DetailSection>
            <DetailRow label="State"><StateChip state={inst.state} /></DetailRow>
            <DetailRow label="Instance" mono>{vrrpInstanceKey(inst)}</DetailRow>
            <DetailRow label="Interface" mono>{inst.interface}</DetailRow>
            <DetailRow label="VRID">{inst.id}</DetailRow>
            <DetailRow label="Priority">{inst.priority || '-'}</DetailRow>
            {(inst.vips ?? []).length > 0 && (
              <DetailRow label="Virtual IPs">
                <div className="flex flex-wrap justify-end gap-1.5">
                  {(inst.vips ?? []).map((vip) => <Badge key={vip} variant="neutral" className="font-mono">{vip}</Badge>)}
                </div>
              </DetailRow>
            )}
            {inst.master_ip && inst.master_ip !== 'this system' && <DetailRow label="Master" mono>{inst.master_ip}</DetailRow>}
          </DetailSection>
          {(inst.peers ?? []).length > 0 && (
            <DetailSection title="Active Peers in Group">
              {inst.peers!.map((peer) => (
                <DetailRow key={peer.ip} label={peer.ip}>
                  prio {peer.priority}{peer.last_seen && ` (seen ${peer.last_seen} ago)`}
                </DetailRow>
              ))}
            </DetailSection>
          )}
        </>
      )}
    </Dialog>
  )
}
