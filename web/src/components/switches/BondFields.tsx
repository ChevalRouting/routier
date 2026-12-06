import { ChoiceRow, ComboRow, EntryRow, PreferencesGroup, ToggleChips } from 'cheval-ui'
import { BOND_MODES } from '@/lib/switchPortEdit'

type BondFieldsShape = {
  name: string
  mode: string
  members: string[]
  candidates: string[]
  onName: (name: string) => void
  onMode: (mode: string) => void
  onMembers: (members: string[]) => void
}

export function BondFields({ name, mode, members, candidates, onName, onMode, onMembers }: BondFieldsShape) {
  const handleToggle = (port: string) => onMembers(members.includes(port) ? members.filter((member) => member !== port) : [...members, port])

  return (
    <PreferencesGroup title="Bond" description="Changing the members, the name or the mode recreates the bond on apply">
      <EntryRow title="Name" value={name} onChange={(e) => onName(e.target.value)} className="font-mono" />
      <ChoiceRow title="Mode" value={mode} choices={BOND_MODES.map((value) => ({ value, label: value }))} onChange={onMode} />
      <ComboRow title="Members">
        <ToggleChips label="Members" mono options={candidates.map((port) => ({ value: port }))} selected={members} onToggle={handleToggle} />
      </ComboRow>
    </PreferencesGroup>
  )
}
