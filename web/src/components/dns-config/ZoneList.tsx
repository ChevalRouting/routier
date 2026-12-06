import { ZoneEditor } from '@/components/dns-config/ZoneEditor'
import { DnsZone, isReverseZone } from '@/components/dns-config/shared'
import { Badge, Button, EmptyState, Pagination, PreferencesGroup, Row, SearchInput, Segmented, Sheet, usePagination } from 'cheval-ui'
import { Globe, Plus, SearchX, Trash2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'

type ZoneKind = 'all' | 'forward' | 'reverse'

type ZoneListShape = {
  zones: DnsZone[]
  onChange: (zones: DnsZone[]) => void
  onActionChange?: (action: React.ReactNode, compact?: React.ReactNode) => void
}

const PAGE_SIZE = 20

export function ZoneList({ zones, onChange, onActionChange }: ZoneListShape) {
  const [q, setQ] = useState('')
  const [kind, setKind] = useState<ZoneKind>('all')
  const [open, setOpen] = useState<number | null>(null)

  const needle = q.trim().toLowerCase()
  const indexed = zones.map((zone, index) => ({ zone, index }))
  const filtered = indexed.filter(({ zone }) => {
    const reverse = isReverseZone(zone.name)
    if (kind === 'forward' && reverse) return false
    if (kind === 'reverse' && !reverse) return false
    if (!needle) return true
    return zone.name.toLowerCase().includes(needle) || (zone.label ?? '').toLowerCase().includes(needle)
  })
  const paged = usePagination(filtered, PAGE_SIZE)
  const { setPage } = paged

  useEffect(() => { setPage(0) }, [needle, kind, setPage])

  const reverseCount = zones.filter((z) => isReverseZone(z.name)).length
  const current = open !== null && open < zones.length ? zones[open] : null

  const add = () => {
    onChange([...zones, { name: '' }])
    setOpen(zones.length)
  }

  const remove = (i: number) => {
    setOpen(null)
    onChange(zones.filter((_, j) => j !== i))
  }

  const addRef = useRef(add)
  addRef.current = add

  useEffect(() => {
    const handleAdd = () => addRef.current()
    onActionChange?.(
      <Button variant="suggested" onClick={handleAdd}><Plus className="h-4 w-4" />Add Zone</Button>,
      <Button variant="ghost" size="icon" onClick={handleAdd} aria-label="Add Zone" title="Add Zone"><Plus className="h-6 w-6 text-primary" /></Button>
    )
    return () => onActionChange?.(null)
  }, [onActionChange])

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <Segmented<ZoneKind>
          value={kind}
          onChange={setKind}
          options={[
            { value: 'all', label: `All (${zones.length})` },
            { value: 'forward', label: `Forward (${zones.length - reverseCount})` },
            { value: 'reverse', label: `Reverse (${reverseCount})` },
          ]}
        />
        <SearchInput value={q} onChange={(e) => setQ(e.target.value)} onClear={() => setQ('')} placeholder="Search zone or label" aria-label="Search Zones" className="w-72 max-w-full" />
      </div>

      {filtered.length === 0 ? (
        needle || kind !== 'all' ? <EmptyState icon={<SearchX />} title="No Results" /> : <EmptyState icon={<Globe />} title="No Zones" />
      ) : (
        <PreferencesGroup>
          {paged.pageItems.map(({ zone, index }) => {
            const label = zone.label?.trim()
            const secondary = (zone.primaries ?? []).length > 0
            return (
              <Row
                key={index}
                onClick={() => setOpen(index)}
                menu={[[{ key: 'remove', label: 'Remove Zone', icon: Trash2, destructive: true, onSelect: () => remove(index) }]]}
                title={label || <span className="font-mono">{zone.name || 'new zone'}</span>}
                subtitle={label ? <span className="font-mono break-all">{zone.name}</span> : undefined}
              >
                <div className="flex items-center gap-2">
                  {!secondary && <span className="text-muted-foreground">{(zone.records ?? []).length} records</span>}
                  <Badge variant={secondary ? 'secondary' : 'default'}>{secondary ? 'Secondary' : 'Primary'}</Badge>
                </div>
              </Row>
            )
          })}
        </PreferencesGroup>
      )}
      <Pagination page={paged.page} totalPages={paged.totalPages} total={paged.total} pageSize={paged.pageSize} onPage={paged.setPage} unit="zones" />

      <Sheet
        open={current !== null}
        onClose={() => setOpen(null)}
        dirty={false}
        title={current ? current.label?.trim() || current.name || 'New Zone' : ''}
      >
        {current && open !== null && (
          <ZoneEditor
            zone={current}
            onChange={(z) => onChange(zones.map((x, j) => (j === open ? z : x)))}
            onRemove={() => remove(open)}
            zones={zones}
            onZonesChange={onChange}
          />
        )}
      </Sheet>
    </div>
  )
}
