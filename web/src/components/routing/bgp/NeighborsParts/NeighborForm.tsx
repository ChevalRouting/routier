import { NeighborAFEditor } from '@/components/routing/bgp/Neighbors'
import { BGPNeighbor } from '@/components/routing/types'
import { checkIP } from '@/lib/validate'
import { ChoiceRow, EntryRow, IntegerEntryRow, PreferencesGroup, SwitchRow, TagInput } from 'cheval-ui'

type NeighborFormShape = {
  neighbor: BGPNeighbor
  onChange: (v: BGPNeighbor) => void
  prefixListNames: string[]
  routeMapNames: string[]
  bfdProfileNames: string[]
  onDirty: () => void
}

export function NeighborForm({
  neighbor, onChange, prefixListNames, routeMapNames, bfdProfileNames, onDirty,
}: NeighborFormShape) {
  const set = (patch: Partial<BGPNeighbor>) => onChange({ ...neighbor, ...patch })

  return (
    <div className="space-y-5">
      <PreferencesGroup>
        <EntryRow title="Peer Address" autoFocus value={neighbor.address} onChange={(e) => set({ address: e.target.value })} placeholder="10.0.0.1" className="font-mono" error={checkIP(neighbor.address)} />
        <IntegerEntryRow optional title="Remote ASN" value={neighbor.remote_asn || null} onValueChange={(v) => set({ remote_asn: v ?? 0 })} placeholder="65001" min={1} max={4294967295} stepper={false} />
        <EntryRow title="Description" value={neighbor.description ?? ''} onChange={(e) => set({ description: e.target.value })} placeholder="Upstream transit" />
        <EntryRow title="Password" type="password" value={neighbor.password ?? ''} onChange={(e) => set({ password: e.target.value })} placeholder="BGP session password" className="font-mono" />
        <EntryRow title="Update Source" value={neighbor.update_source ?? ''} onChange={(e) => set({ update_source: e.target.value })} placeholder="lo, 10.0.0.1…" className="font-mono" />
        <IntegerEntryRow optional title="eBGP Multihop" help="TTL in hops, 0 disables" value={neighbor.ebgp_multihop ?? null} onValueChange={(v) => set({ ebgp_multihop: v ?? undefined })} placeholder="Disabled" min={0} max={255} />
        <SwitchRow title="Disable Connected Check" checked={!!neighbor.disable_connected_check} onCheckedChange={(v) => set({ disable_connected_check: v })} />
        <SwitchRow title="Passive" subtitle="Do not initiate the connection" checked={!!neighbor.passive} onCheckedChange={(v) => set({ passive: v || undefined })} />
        <SwitchRow title="Shutdown (administratively down)" checked={!!neighbor.shutdown} onCheckedChange={(v) => set({ shutdown: v || undefined })} />
        <SwitchRow title="Enable BFD" checked={!!neighbor.bfd} onCheckedChange={(v) => set({ bfd: v, bfd_profile: v ? neighbor.bfd_profile : undefined })} />
        {neighbor.bfd && (
          <ChoiceRow
            title="BFD Profile"
            help={bfdProfileNames.length === 0 ? 'No profiles, define them in the BFD tab' : undefined}
            value={neighbor.bfd_profile ?? ''}
            choices={[{ value: '', label: 'Default Timers' }, ...bfdProfileNames.map((name) => ({ value: name, label: name }))]}
            onChange={(v) => set({ bfd_profile: v || undefined })}
          />
        )}
      </PreferencesGroup>

      <PreferencesGroup title="Additional Directives" description="Appended verbatim as neighbor <addr> …">
        <div className="px-4 py-3">
          <TagInput label="Additional Directives" values={neighbor.extra ?? []} onChange={(v) => set({ extra: v.length ? v : undefined })} placeholder="timers 10 30" mono />
        </div>
      </PreferencesGroup>

      <NeighborAFEditor
        afs={neighbor.address_families ?? {}}
        onChange={(v) => set({ address_families: v })}
        prefixListNames={prefixListNames}
        routeMapNames={routeMapNames}
        onDirty={onDirty}
      />
    </div>
  )
}
