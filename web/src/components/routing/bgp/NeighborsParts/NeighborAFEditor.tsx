import { RowMenu } from '@/components/routing/RowMenu'
import { NameChoiceRow } from '@/components/routing/shared'
import { BGPNeighborAF, STANDARD_AFS } from '@/components/routing/types'
import { ComboRow, IntegerEntryRow, MenuButton, PreferencesGroup, Row, SwitchRow, TableGroup, TagInput } from 'cheval-ui'
import { Plus } from 'lucide-react'

type NeighborAFEditorShape = {
  afs: Record<string, BGPNeighborAF>
  onChange: (v: Record<string, BGPNeighborAF>) => void
  prefixListNames: string[]
  routeMapNames: string[]
  onDirty: () => void
}

export function NeighborAFEditor({
  afs, onChange, prefixListNames, routeMapNames, onDirty,
}: NeighborAFEditorShape) {
  const configured = Object.keys(afs)
  const available = STANDARD_AFS.filter((af) => !configured.includes(af))

  const upd = (name: string, patch: Partial<BGPNeighborAF>) => {
    onChange({ ...afs, [name]: { ...afs[name], ...patch } })
    onDirty()
  }
  const remove = (name: string) => {
    const next = { ...afs }; delete next[name]; onChange(next); onDirty()
  }
  const add = (name: string) => {
    if (name in afs) return
    onChange({ ...afs, [name]: {} }); onDirty()
  }

  return (
    <TableGroup
      title="Per-Neighbor Address Families"
      className="space-y-4"
      header={available.length > 0 && (
        <MenuButton label="Add Address Family" sections={[available.map((af) => ({ key: af, label: af, onSelect: () => add(af) }))]} className="h-[var(--control-height-sm)] px-2">
          <Plus className="h-4 w-4" aria-hidden="true" />Add Address Family
        </MenuButton>
      )}
    >
      {configured.length === 0 && (
        <PreferencesGroup>
          <Row title={<span className="text-muted-foreground">No address families</span>} />
        </PreferencesGroup>
      )}
      {configured.map((afName) => {
        const af = afs[afName] ?? {}
        return (
          <PreferencesGroup
            key={afName}
            title={afName}
            header={<RowMenu label={`${afName} Actions`} removeLabel="Remove Address Family" onRemove={() => remove(afName)} />}
          >
            <SwitchRow title="Activate in This Address Family" checked={!af.disabled} onCheckedChange={(v) => upd(afName, { disabled: !v })} />
            <SwitchRow title="Soft Reconfiguration Inbound" checked={!!af.soft_reconfiguration} onCheckedChange={(v) => upd(afName, { soft_reconfiguration: v })} />
            <SwitchRow title="Advertise Default Route (default-originate)" checked={!!af.default_originate} onCheckedChange={(v) => upd(afName, { default_originate: v })} />
            <SwitchRow title="Next-Hop-Self" checked={!!af.next_hop_self} onCheckedChange={(v) => upd(afName, { next_hop_self: v })} />
            <SwitchRow title="Route-Reflector Client" checked={!!af.route_reflector_client} onCheckedChange={(v) => upd(afName, { route_reflector_client: v })} />
            <SwitchRow title="Remove Private ASNs (remove-private-AS)" checked={!!af.remove_private_as} onCheckedChange={(v) => upd(afName, { remove_private_as: v })} />
            <IntegerEntryRow optional title="Allowas-In" value={af.allowas_in || null} onValueChange={(v) => upd(afName, { allowas_in: v || undefined })} placeholder="Off" min={0} max={10} />
            <IntegerEntryRow optional title="Weight" value={af.weight || null} onValueChange={(v) => upd(afName, { weight: v || undefined })} placeholder="Default" min={0} max={65535} />
            <NameChoiceRow title="Inbound Prefix List" value={af.prefix_list_in} onChange={(v) => upd(afName, { prefix_list_in: v })} names={prefixListNames} />
            <NameChoiceRow title="Outbound Prefix List" value={af.prefix_list_out} onChange={(v) => upd(afName, { prefix_list_out: v })} names={prefixListNames} />
            <NameChoiceRow title="Inbound Route Map" value={af.route_map_in} onChange={(v) => upd(afName, { route_map_in: v })} names={routeMapNames} />
            <NameChoiceRow title="Outbound Route Map" value={af.route_map_out} onChange={(v) => upd(afName, { route_map_out: v })} names={routeMapNames} />
            <ComboRow title="Additional Directives">
              <TagInput values={af.extra ?? []} onChange={(v) => upd(afName, { extra: v.length ? v : undefined })} placeholder="send-community extended" mono />
            </ComboRow>
          </PreferencesGroup>
        )
      })}
    </TableGroup>
  )
}
