import { RouteMapEntryCard, RouteMapRow } from '@/components/routing/bgp/RouteMaps'
import { newId } from '@/components/routing/shared'
import { Button, PreferencesGroup, Row, TableGroup } from 'cheval-ui'
import { Plus } from 'lucide-react'

type RouteMapFormShape = {
  rows: RouteMapRow[]
  onChange: (v: RouteMapRow[]) => void
  prefixListNames: string[]
  callTargets: string[]
}

export function RouteMapForm({
  rows, onChange, prefixListNames, callTargets,
}: RouteMapFormShape) {
  const updEntry = (id: number, patch: Partial<RouteMapRow>) =>
    onChange(rows.map((r) => (r._id === id ? { ...r, ...patch } : r)))
  const delEntry = (id: number) => onChange(rows.filter((r) => r._id !== id))
  const addEntry = () => {
    const maxSeq = rows.reduce((m, r) => Math.max(m, r.seq), 0)
    onChange([...rows, { _id: newId(), seq: maxSeq + 10, action: 'permit', match: [], set: [], call: '', on_match: '', continue: 0 }])
  }

  return (
    <TableGroup
      title="Entries"
      className="space-y-4"
      header={<Button variant="ghost" size="sm" onClick={addEntry}><Plus className="h-4 w-4" aria-hidden="true" />Add Entry</Button>}
    >
      {rows.length === 0 ? (
        <PreferencesGroup>
          <Row title={<span className="text-muted-foreground">No entries</span>} />
        </PreferencesGroup>
      ) : (
        [...rows].sort((a, b) => a.seq - b.seq).map((row) => (
          <RouteMapEntryCard
            key={row._id}
            row={row}
            onChange={(patch) => updEntry(row._id, patch)}
            onDelete={() => delEntry(row._id)}
            prefixListNames={prefixListNames}
            callTargets={callTargets}
          />
        ))
      )}
    </TableGroup>
  )
}
