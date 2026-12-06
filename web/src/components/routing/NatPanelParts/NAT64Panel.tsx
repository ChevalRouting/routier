import { EntityRow } from '@/components/ui/EntityRow'
import { Button, EmptyState, NoticeBanner, PreferencesGroup, Sheet, StatusChip } from 'cheval-ui'
import { Plus, Shuffle } from 'lucide-react'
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
  const description = 'Enable IPv6 clients to reach IPv4 through Jool. Each instance has its own translation prefix, discovered through PREF64 router advertisements.'

  return (
    <div className="space-y-6">
      {!available && <NoticeBanner intent="info" title="NAT64 Unavailable">Install routier-nat64 for the running kernel to enable NAT64.</NoticeBanner>}
      {subnets.length === 0 ? (
        <EmptyState
          icon={<Shuffle />}
          title="No NAT64 Subnets"
          message={description}
          action={<Button variant="outline" onClick={add} disabled={!available}><Plus className="h-4 w-4" aria-hidden="true" />Add Subnet…</Button>}
        />
      ) : (
        <PreferencesGroup
          title="NAT64 Subnets"
          description={description}
          header={<Button variant="ghost" size="sm" onClick={add} disabled={!available}><Plus className="h-4 w-4" aria-hidden="true" />Add Subnet…</Button>}
        >
          {subnets.map((subnet) => (
            <EntityRow key={subnet.key} title={subnet.name} onOpen={() => setSelected(subnet.key)} onRemove={() => remove(subnet.key)} removeLabel="Remove Subnet">
              <span className="text-muted-foreground">{subnet.source || 'Choose a subnet'} → {subnet.egress || 'Choose an egress'}</span>
              <StatusChip intent={subnet.enabled ? 'success' : 'neutral'} label={subnet.enabled ? 'Enabled' : 'Disabled'} />
            </EntityRow>
          ))}
        </PreferencesGroup>
      )}
      <Sheet open={entry !== undefined} onClose={() => setSelected(null)} title={entry?.name || 'NAT64 Subnet'} dirty={false}>
        {entry && <NAT64Editor entry={entry} entries={subnets} onChange={update} />}
      </Sheet>
    </div>
  )
}
