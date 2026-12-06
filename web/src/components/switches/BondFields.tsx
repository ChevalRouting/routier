import { Button, ChoiceRow, ComboRow, EntryRow, PreferencesGroup } from 'cheval-ui'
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
        <div className="flex flex-wrap gap-1.5">
          {candidates.map((port) => (
            <Button key={port} size="sm" variant={members.includes(port) ? 'suggested' : 'outline'} aria-pressed={members.includes(port)} className="font-mono" onClick={() => handleToggle(port)}>
              {port}
            </Button>
          ))}
        </div>
      </ComboRow>
    </PreferencesGroup>
  )
}
