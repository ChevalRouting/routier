import { NumberRow } from '@/components/ui/NumberRow'
import { EntryRow, PreferencesGroup, SwitchRow } from 'cheval-ui'
import { nat64NameError, type NAT64Row } from './nat64'

type NAT64EditorProps = {
  entry: NAT64Row
  entries: NAT64Row[]
  onChange: (patch: Partial<NAT64Row>) => void
}

export function NAT64Editor({ entry, entries, onChange }: NAT64EditorProps) {
  return (
    <div className="space-y-6">
      <PreferencesGroup title="Subnet">
        <EntryRow title="Name" value={entry.name} onChange={(event) => onChange({ name: event.target.value })} error={nat64NameError(entry, entries)} />
        <SwitchRow title="Enable NAT64" checked={entry.enabled} onCheckedChange={(enabled) => onChange({ enabled })} />
        <EntryRow title="Client Interface" value={entry.interface ?? ''} onChange={(event) => onChange({ interface: event.target.value })} placeholder="public" />
        <EntryRow title="Client VRF" help="Translates for clients in this VRF instead of one interface." value={entry.vrf ?? ''} onChange={(event) => onChange({ vrf: event.target.value })} placeholder="infra" />
        <EntryRow title="IPv6 Source Subnet" value={entry.source} onChange={(event) => onChange({ source: event.target.value })} placeholder="2001:db8:1::/64" />
        <NumberRow title="Instance ID" value={entry.id} onChange={(id) => onChange({ id: id ?? 0 })} />
      </PreferencesGroup>
      <PreferencesGroup title="IPv4 Egress">
        <EntryRow title="Egress Interface" value={entry.egress} onChange={(event) => onChange({ egress: event.target.value })} placeholder="wg-exit" />
        <EntryRow title="Gateway" value={entry.gateway || ''} onChange={(event) => onChange({ gateway: event.target.value })} placeholder="192.0.2.1" />
        <EntryRow title="Translation Address" help="Use a dedicated unused IPv4 address, unique across instances." value={entry.pool4} onChange={(event) => onChange({ pool4: event.target.value })} placeholder="192.0.2.64" />
      </PreferencesGroup>
      <PreferencesGroup title="Discovery and DNS">
        <EntryRow title="NAT64 Prefix" value={entry.prefix ?? '64:ff9b::/96'} onChange={(event) => onChange({ prefix: event.target.value })} placeholder="64:ff9b::/96" help="Blank uses 64:ff9b::/96. Supported lengths: /32, /40, /48, /56, /64 and /96." />
        <SwitchRow title="DNS64" subtitle="Synthesize AAAA records for clients in this subnet" checked={entry.dns64} onCheckedChange={(dns64) => onChange({ dns64 })} />
        <p className="p-4 text-sm text-muted-foreground">PREF64 advertises this instance’s prefix on the client interface. Changing translation settings replaces the instance and interrupts its active sessions. Renaming it or changing DNS64 preserves translation sessions.</p>
      </PreferencesGroup>
    </div>
  )
}
