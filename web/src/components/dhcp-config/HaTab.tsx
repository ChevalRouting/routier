import { DhcpConfigData, DhcpHA, DhcpHAMode, DhcpHAPeer } from '@/components/dhcp-config/shared'
import { Button, ChoiceRow, EntryRow, IntegerEntryRow, PreferencesGroup, SwitchRow } from 'cheval-ui'
import { Plus, Trash2 } from 'lucide-react'

type HaTabShape = {
  cfg: DhcpConfigData
  ifaceNames: string[]
  onChange: (next: DhcpConfigData) => void
}

type PeerGroupShape = {
  index: number
  peer: DhcpHAPeer
  roles: string[]
  onChange: (next: DhcpHAPeer) => void
  onRemove: () => void
}

const MODES = [
  { value: 'hot-standby', label: 'Hot Standby' },
  { value: 'load-balancing', label: 'Load Balancing' },
]

const ROLES: Record<DhcpHAMode, string[]> = {
  'hot-standby': ['primary', 'standby', 'backup'],
  'load-balancing': ['primary', 'secondary', 'backup'],
}

const EMPTY_HA: DhcpHA = {
  interface: '',
  peers: [
    { name: '', address: '', role: 'primary' },
    { name: '', address: '', role: 'standby' },
  ],
}

function PeerGroup({ index, peer, roles, onChange, onRemove }: PeerGroupShape) {
  const remove = (
    <Button variant="ghost" onClick={onRemove}>
      <Trash2 className="h-4 w-4" />Remove
    </Button>
  )

  return (
    <PreferencesGroup title={`Peer ${index + 1}`} header={remove}>
      <EntryRow title="Name" value={peer.name} onChange={(e) => onChange({ ...peer, name: e.target.value })} placeholder="rt1" className="font-mono" />
      <EntryRow title="Address" help="This peer's address on the HA interface" value={peer.address} onChange={(e) => onChange({ ...peer, address: e.target.value })} placeholder="10.0.0.1" className="font-mono" />
      <ChoiceRow title="Role" value={peer.role} choices={roles.map((role) => ({ value: role, label: role }))} onChange={(role) => onChange({ ...peer, role })} />
      <SwitchRow title="Automatic Failover" subtitle="Take over the peer's clients when it stops answering" checked={peer.auto_failover !== false} onCheckedChange={(v) => onChange({ ...peer, auto_failover: v ? undefined : false })} />
    </PreferencesGroup>
  )
}

export function HaTab({ cfg, ifaceNames, onChange }: HaTabShape) {
  const ha = cfg.ha ?? EMPTY_HA
  const mode = ha.mode ?? 'hot-standby'
  const roles = ROLES[mode]
  const write = (next: DhcpHA) => onChange({ ...cfg, ha: next })
  const set = <K extends keyof DhcpHA>(k: K, v: DhcpHA[K]) => write({ ...ha, [k]: v })
  const setPeers = (peers: DhcpHAPeer[]) => set('peers', peers)
  const extraIface = ha.interface && !ifaceNames.includes(ha.interface) ? [ha.interface] : []

  const handleMode = (value: string) => {
    const next = value as DhcpHAMode
    const partner = next === 'hot-standby' ? 'standby' : 'secondary'
    const peers = ha.peers.map((peer) => (ROLES[next].includes(peer.role) ? peer : { ...peer, role: partner }))
    write({ ...ha, mode: next === 'hot-standby' ? undefined : next, peers })
  }

  const addPeer = (
    <Button onClick={() => setPeers([...ha.peers, { name: '', address: '', role: 'backup' }])}>
      <Plus className="h-4 w-4" />Add Peer
    </Button>
  )

  const modeHelp = mode === 'hot-standby'
    ? 'The primary serves every client, the standby takes over on failure'
    : 'The primary and secondary split clients, each takes over the whole pool on failure'

  return (
    <div className="space-y-5">
      <PreferencesGroup description="Use the same settings on every router">
        <SwitchRow title="Pair Kea With Its Peers" checked={!!ha.enabled} onCheckedChange={(v) => set('enabled', v || undefined)} />
      </PreferencesGroup>

      {ha.enabled && (
        <>
          <PreferencesGroup title="Relationship">
            <ChoiceRow title="Mode" value={mode} choices={MODES} onChange={handleMode} help={modeHelp} />
            <ChoiceRow
              title="Interface"
              help="The link the peers reach each other on"
              value={ha.interface}
              choices={[...(ha.interface ? [] : [{ value: '', label: 'Pick the HA link', disabled: true }]), ...[...ifaceNames, ...extraIface].map((name) => ({ value: name, label: name }))]}
              onChange={(v) => set('interface', v)}
            />
            <EntryRow title="This Server" help="The peer name of this router, defaults to the hostname" value={ha.this_server ?? ''} onChange={(e) => set('this_server', e.target.value || undefined)} placeholder="hostname" className="font-mono" />
            <IntegerEntryRow title="DHCPv4 Port" optional min={1} max={65535} value={ha.port} onValueChange={(v) => set('port', v ?? undefined)} placeholder="8004" />
            <IntegerEntryRow title="DHCPv6 Port" optional min={1} max={65535} value={ha.port6} onValueChange={(v) => set('port6', v ?? undefined)} placeholder="8006" />
            <SwitchRow title="Open the HA Ports" subtitle="Accept the peers on the interface in the firewall" checked={!!ha.allow_inbound} onCheckedChange={(v) => set('allow_inbound', v || undefined)} />
          </PreferencesGroup>

          <div className="flex flex-wrap items-end justify-between gap-3 px-4">
            <h2 className="min-w-0 flex-1 text-sm font-semibold">Peers<span className="mt-0.5 block text-xs font-normal text-muted-foreground">List every peer, this router included; backup peers only receive lease updates</span></h2>
            {addPeer}
          </div>

          {ha.peers.map((peer, i) => (
            <PeerGroup
              key={i}
              index={i}
              peer={peer}
              roles={roles}
              onChange={(next) => setPeers(ha.peers.map((p, j) => (j === i ? next : p)))}
              onRemove={() => setPeers(ha.peers.filter((_, j) => j !== i))}
            />
          ))}
        </>
      )}
    </div>
  )
}
