import { EntityRow } from '@/components/ui/EntityRow'
import { Badge, Button, EmptyState, PreferencesGroup, Sheet } from 'cheval-ui'
import { useState } from 'react'
import { NAT64Editor } from './NAT64Editor'
import type { NAT64Row } from './nat64'

type NAT64PanelProps = {
  available: boolean
  subnets: NAT64Row[]
  onChange: (subnets: NAT64Row[]) => void
}

export function NAT64Panel({ available, subnets, onChange }: NAT64PanelProps) {
  const [selected, setSelected] = useState<string | null>(null)
  const entry = subnets.find((subnet) => subnet.key === selected)

  const add = () => {
    let id = 1
    const used = new Set(subnets.map((subnet) => subnet.id))
    while (used.has(id) || subnets.some((subnet) => subnet.name === `subnet-${id}`)) id++
    const key = crypto.randomUUID()
    onChange([...subnets, { key, name: `subnet-${id}`, enabled: false, id, interface: '', source: '', egress: '', pool4: '', prefix: '64:ff9b::/96', dns64: true }])
    setSelected(key)
  }
  const update = (patch: Partial<NAT64Row>) => onChange(subnets.map((subnet) => subnet.key === selected ? { ...subnet, ...patch } : subnet))
  const remove = (key: string) => {
    onChange(subnets.filter((subnet) => subnet.key !== key))
    if (selected === key) setSelected(null)
  }
  const addButton = <Button variant="outline" size="sm" onClick={add} disabled={!available}>Add Subnet</Button>

  return (
    <div className="space-y-6">
      {!available && <p role="status" className="text-sm text-muted-foreground">Install routier-nat64 for the running kernel to enable NAT64.</p>}
      <p className="text-sm text-muted-foreground">Enable IPv6 clients to reach IPv4 through Jool. Each instance has its own translation prefix, discovered through PREF64 router advertisements.</p>
      {subnets.length === 0 ? (
        <EmptyState title="No NAT64 Subnets" action={addButton} />
      ) : (
        <PreferencesGroup title="NAT64 Subnets" header={addButton}>
          {subnets.map((subnet) => (
            <EntityRow key={subnet.key} title={subnet.name} onOpen={() => setSelected(subnet.key)} onRemove={() => remove(subnet.key)}>
              <span className="text-sm">{subnet.source || 'Choose a subnet'} → {subnet.egress || 'Choose an egress'}</span>
              <Badge variant="secondary">{subnet.enabled ? 'Enabled' : 'Disabled'}</Badge>
            </EntityRow>
          ))}
        </PreferencesGroup>
      )}
      <Sheet open={entry !== undefined} onClose={() => setSelected(null)} title={entry?.name || 'NAT64 Subnet'}>
        {entry && <NAT64Editor entry={entry} entries={subnets} onChange={update} />}
      </Sheet>
    </div>
  )
}
