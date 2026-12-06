import { RouteSentence } from '@/components/routing/StaticRoutesParts/RouteSentence'
import { Button, EmptyState, PreferencesGroup } from 'cheval-ui'
import { Plus, RouteOff } from 'lucide-react'
import React from 'react'
import { useSectionAction } from './sectionAction'
import { newId } from './shared'
import { StaticRoute } from './types'

type StaticRoutesTabShape = {
  rows: RouteRow[]
  setRows: React.Dispatch<React.SetStateAction<RouteRow[]>>
  onDirty: () => void
}

export interface RouteRow extends StaticRoute { id: number }

export function StaticRoutesTab({
  rows, setRows, onDirty,
}: StaticRoutesTabShape) {
  const add = () => { setRows((p) => [...p, { id: newId(), destination: '', via: '', dev: '', metric: 0 }]); onDirty() }
  const remove = (id: number) => { setRows((p) => p.filter((r) => r.id !== id)); onDirty() }
  const upd = (id: number, patch: Partial<RouteRow>) => { setRows((p) => p.map((r) => (r.id === id ? { ...r, ...patch } : r))); onDirty() }
  useSectionAction('Add Route', add)

  if (rows.length === 0) {
    return (
      <EmptyState
        icon={<RouteOff />}
        title="No Static Routes"
        action={<Button variant="suggested" onClick={add}><Plus className="h-4 w-4" aria-hidden="true" />Add Route</Button>}
      />
    )
  }

  return (
    <PreferencesGroup>
      {rows.map((row) => (
        <RouteSentence key={row.id} row={row} onChange={(patch) => upd(row.id, patch)} onRemove={() => remove(row.id)} />
      ))}
    </PreferencesGroup>
  )
}
