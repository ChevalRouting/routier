import { EntityRow } from '@/components/ui/EntityRow'
import { Button, EmptyState, EntryRow, IntegerEntryRow, PreferencesGroup, Sheet } from 'cheval-ui'
import { Layers, Plus } from 'lucide-react'
import React, { useState } from 'react'
import { useSectionAction } from './sectionAction'
import { newId } from './shared'

type VRFsTabShape = {
  rows: VRFRow[]
  setRows: React.Dispatch<React.SetStateAction<VRFRow[]>>
  onDirty: () => void
}

export interface VRFRow { _id: number; name: string; table: number }

const TABLE_OFFSET = 40000

function nextTable(rows: VRFRow[]): number {
  let max = TABLE_OFFSET - 1
  for (const r of rows) {
    if (r.table > max) max = r.table
  }
  return max + 1
}

export function VRFsTab({
  rows, setRows, onDirty,
}: VRFsTabShape) {
  const [openId, setOpenId] = useState<number | null>(null)
  const add = () => {
    const id = newId()
    setRows((p) => [...p, { _id: id, name: '', table: nextTable(p) }])
    onDirty()
    setOpenId(id)
  }
  const remove = (id: number) => { setRows((p) => p.filter((r) => r._id !== id)); onDirty() }
  const upd = (id: number, patch: Partial<VRFRow>) => { setRows((p) => p.map((r) => (r._id === id ? { ...r, ...patch } : r))); onDirty() }
  const open = rows.find((r) => r._id === openId) ?? null

  useSectionAction('Add VRF…', add)

  return (
    <>
      {rows.length === 0 ? (
        <EmptyState
          icon={<Layers />}
          title="No VRFs"
          message="New VRFs take the next free table from 40000"
          action={<Button variant="suggested" onClick={add}><Plus className="h-4 w-4" aria-hidden="true" />Add VRF…</Button>}
        />
      ) : (
        <PreferencesGroup title="VRFs" description="New VRFs take the next free table from 40000">
          {rows.map((row) => (
            <EntityRow key={row._id} title={row.name} placeholder="New VRF" onOpen={() => setOpenId(row._id)} onRemove={() => remove(row._id)} removeLabel="Remove VRF">
              <span className="font-mono text-muted-foreground">table {row.table}</span>
            </EntityRow>
          ))}
        </PreferencesGroup>
      )}

      <Sheet open={open !== null} onClose={() => setOpenId(null)} title={open?.name || 'New VRF'} dirty={false}>
        {open && (
          <PreferencesGroup>
            <EntryRow title="Name" autoFocus={!open.name} value={open.name} onChange={(e) => upd(open._id, { name: e.target.value })} placeholder="red" className="font-mono" />
            <IntegerEntryRow
              optional
              title="Table ID"
              value={open.table || null}
              onValueChange={(v) => upd(open._id, { table: v ?? 0 })}
              placeholder="40000"
              min={1}
              max={4294967295}
            />
          </PreferencesGroup>
        )}
      </Sheet>
    </>
  )
}
