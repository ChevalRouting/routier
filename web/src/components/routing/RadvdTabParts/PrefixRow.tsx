import { RADVDPrefix } from '@/components/routing/RadvdTab'
import { RowMenu } from '@/components/routing/RowMenu'
import { EntryRow, PreferencesGroup, SwitchRow } from 'cheval-ui'

type PrefixRowShape = {
  prefix: RADVDPrefix
  onChange: (p: RADVDPrefix) => void
  onDelete: () => void
}

export function PrefixRow({
  prefix,
  onChange,
  onDelete,
}: PrefixRowShape) {
  const set = <K extends keyof RADVDPrefix>(k: K, v: RADVDPrefix[K]) =>
    onChange({ ...prefix, [k]: v })

  return (
    <PreferencesGroup
      title={prefix.prefix || 'New Prefix'}
      header={<RowMenu label="Prefix Actions" removeLabel="Remove Prefix" onRemove={onDelete} />}
    >
      <EntryRow title="Prefix" value={prefix.prefix} onChange={(e) => set('prefix', e.target.value)} placeholder="2001:db8::/64" className="font-mono" />
      <SwitchRow title="On-Link (L)" checked={!!prefix.adv_on_link} onCheckedChange={(v) => set('adv_on_link', v || undefined)} />
      <SwitchRow title="Autonomous (A)" checked={!!prefix.adv_autonomous} onCheckedChange={(v) => set('adv_autonomous', v || undefined)} />
      <SwitchRow title="Router Address (R)" checked={!!prefix.adv_router_addr} onCheckedChange={(v) => set('adv_router_addr', v || undefined)} />
      <EntryRow title="Valid Lifetime" value={prefix.adv_valid_lifetime ?? ''} onChange={(e) => set('adv_valid_lifetime', e.target.value || undefined)} placeholder="86400 or infinity" className="font-mono" />
      <EntryRow title="Preferred Lifetime" value={prefix.adv_preferred_lifetime ?? ''} onChange={(e) => set('adv_preferred_lifetime', e.target.value || undefined)} placeholder="14400 or infinity" className="font-mono" />
    </PreferencesGroup>
  )
}
