import type { ConfigVRFL3VNI } from '@/api'
import { EntityRow } from '@/components/ui/EntityRow'
import { checkCIDR } from '@/lib/validate'
import { EmptyState, EntryRow, IntegerEntryRow, PreferencesGroup, Sheet, TagInput } from 'cheval-ui'
import { NewButton } from '@/components/ui/NewButton'
import { Layers } from 'lucide-react'
import React, { useState } from 'react'
import { useSectionAction } from './sectionAction'
import { newId } from './shared'

type VRFsTabShape = {
  rows: VRFRow[]
  setRows: React.Dispatch<React.SetStateAction<VRFRow[]>>
  onDirty: () => void
}

export interface VRFRow { _id: number; name: string; table: number; addresses: string[]; l3vni?: ConfigVRFL3VNI }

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
    setRows((p) => [...p, { _id: id, name: '', table: nextTable(p), addresses: [] }])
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
          action={<NewButton label="Add VRF…" onClick={add} />}
        />
      ) : (
        <PreferencesGroup title="VRFs">
          {rows.map((row) => (
            <EntityRow key={row._id} title={row.name} placeholder="New VRF" onOpen={() => setOpenId(row._id)} onRemove={() => remove(row._id)} removeLabel="Remove VRF">
              <span className="font-mono text-muted-foreground">table {row.table}</span>
            </EntityRow>
          ))}
        </PreferencesGroup>
      )}

      <Sheet open={open !== null} onClose={() => setOpenId(null)} title={open?.name || 'New VRF'} dirty={false}>
        {open && (
          <>
            <PreferencesGroup>
              <EntryRow title="Name" autoFocus={!open.name} value={open.name} onChange={(e) => upd(open._id, { name: e.target.value })} placeholder="red" className="font-mono" />
              <IntegerEntryRow
                optional
                title="Table ID"
                value={open.table || null}
                onValueChange={(v) => upd(open._id, { table: v ?? 0 })}
                placeholder="Automatic"
                min={1}
                max={4294967295}
              />
            </PreferencesGroup>
            <PreferencesGroup>
              <TagInput title="Addresses" help="Source addresses for traffic the router sends in this VRF" values={open.addresses} onChange={(v) => upd(open._id, { addresses: v })} placeholder="192.0.2.1/32" mono validate={checkCIDR} />
            </PreferencesGroup>
          </>
        )}
      </Sheet>
    </>
  )
}
