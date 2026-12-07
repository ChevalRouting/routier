import type { TypesVRRPInstanceStatus as VRRPInstanceStatus } from '@/api'
import { Badge, DetailHeader, DetailRow, DetailSection, Sheet, StateChip } from 'cheval-ui'

type VRRPInstanceSheetShape = { inst: VRRPInstanceStatus | null; onClose: () => void }

export function vrrpInstanceKey(inst: VRRPInstanceStatus): string {
  return `VI_${inst.interface}_${inst.id}`
}

export function VRRPInstanceSheet({ inst, onClose }: VRRPInstanceSheetShape) {
  return (
    <Sheet open={inst !== null} onClose={onClose} title={inst ? inst.name || vrrpInstanceKey(inst) : 'VRRP Instance'} inspector dirty={false}>
      {inst && (
        <>
          <DetailHeader status={<StateChip state={inst.state} />} />
          <DetailSection>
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
    </Sheet>
  )
}
