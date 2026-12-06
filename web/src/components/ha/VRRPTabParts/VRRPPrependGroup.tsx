import { VRRPBGPPrepend } from '@/components/ha/types'
import { checkCIDR, checkIP } from '@/lib/validate'
import { ComboRow, IntegerEntryRow, PreferencesGroup, SwitchRow, TagInput } from 'cheval-ui'

type VRRPPrependGroupShape = {
  prepend?: VRRPBGPPrepend
  onChange: (prepend: VRRPBGPPrepend | undefined) => void
}

const DEFAULT_COUNT = 3

const MAX_COUNT = 10

export function VRRPPrependGroup({ prepend, onChange }: VRRPPrependGroupShape) {
  const handleEnabled = (on: boolean) => onChange(on ? {} : undefined)
  const handleCount = (count: number | null) => onChange({ ...prepend, count: count === null || count === DEFAULT_COUNT ? undefined : count })
  const handleNeighbors = (neighbors: string[]) => onChange({ ...prepend, neighbors: neighbors.length ? neighbors : undefined })
  const handlePrefixes = (prefixes: string[]) => onChange({ ...prepend, prefixes: prefixes.length ? prefixes : undefined })

  return (
    <PreferencesGroup title="BGP While not Master" description="Prepends the local AS while BACKUP or FAULT so peers prefer the master">
      <SwitchRow title="Prepend Routes" checked={!!prepend} onCheckedChange={handleEnabled} />
      {prepend && (
        <>
          <IntegerEntryRow title="Prepend Count" optional min={1} max={MAX_COUNT} value={prepend.count ?? null} placeholder={String(DEFAULT_COUNT)} onValueChange={handleCount} />
          <ComboRow title="Prefixes" subtitle="Empty prepends every route">
            <TagInput values={prepend.prefixes ?? []} onChange={handlePrefixes} placeholder="203.0.113.0/24" mono validate={checkCIDR} />
          </ComboRow>
          <ComboRow title="Neighbors" subtitle="Empty applies to every eBGP neighbor">
            <TagInput values={prepend.neighbors ?? []} onChange={handleNeighbors} placeholder="192.0.2.1" mono validate={checkIP} />
          </ComboRow>
        </>
      )}
    </PreferencesGroup>
  )
}
