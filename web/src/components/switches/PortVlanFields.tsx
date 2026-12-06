import { ChoiceRow, PreferencesGroup, VLANPicker, type VLANOption } from 'cheval-ui'
import type { SwitchPortDefinition } from '@/lib/switches'

type PortVlanFieldsShape = {
  title: string
  port: SwitchPortDefinition
  vlans: VLANOption[]
  onChange: (port: SwitchPortDefinition) => void
}

const NO_NATIVE = '0'

const VLAN_MODES = [
  { value: 'access', label: 'Access' },
  { value: 'trunk', label: 'Trunk' },
]

export function PortVlanFields({ title, port, vlans, onChange }: PortVlanFieldsShape) {
  const tagged = port.tagged ?? []

  const handleMode = (mode: string) => {
    if (mode === 'access') onChange({ mode: 'access', vlan: port.vlan ?? port.native ?? vlans[0]?.vid })
    else onChange({ mode: 'trunk', native: port.vlan ?? 0, tagged })
  }

  const handleToggle = (vid: number) => onChange({ ...port, tagged: tagged.includes(vid) ? tagged.filter((id) => id !== vid) : [...tagged, vid] })

  return (
    <PreferencesGroup title={title}>
      <ChoiceRow title="VLAN Mode" value={port.mode} choices={VLAN_MODES} onChange={handleMode} help={port.mode === 'access' ? 'Untagged traffic on one VLAN' : 'Tagged VLANs, with an optional untagged native VLAN'} />
      {port.mode === 'access' && (
        <ChoiceRow
          title="VLAN"
          value={port.vlan ? String(port.vlan) : ''}
          choices={[...(port.vlan ? [] : [{ value: '', label: 'Pick a VLAN', disabled: true }]), ...vlans.map((option) => ({ value: String(option.vid), label: option.name ? `${option.vid} ${option.name}` : String(option.vid) }))]}
          onChange={(value) => onChange({ mode: 'access', vlan: Number(value) })}
        />
      )}
      {port.mode === 'trunk' && (
        <>
          <ChoiceRow
            title="Native VLAN"
            value={String(port.native ?? 0)}
            choices={[{ value: NO_NATIVE, label: 'None (tagged only)' }, ...vlans.map((option) => ({ value: String(option.vid), label: option.name ? `${option.vid} ${option.name}` : String(option.vid) }))]}
            onChange={(value) => onChange({ ...port, native: Number(value) || undefined })}
          />
          <VLANPicker options={vlans} selected={tagged} onToggle={handleToggle} emptyLabel="Declare VLAN interfaces first" />
        </>
      )}
    </PreferencesGroup>
  )
}
