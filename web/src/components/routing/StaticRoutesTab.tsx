import { RouteSentence } from '@/components/routing/StaticRoutesParts/RouteSentence'
import { EmptyState, PreferencesGroup } from 'cheval-ui'
import { NewButton } from '@/components/ui/NewButton'
import { RouteOff } from 'lucide-react'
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
        action={<NewButton label="Add Route" onClick={add} />}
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
