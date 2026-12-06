import { emptyNeighbor, NeighborForm } from '@/components/routing/bgp/Neighbors'
import { RowMenu } from '@/components/routing/RowMenu'
import { useSectionAction } from '@/components/routing/sectionAction'
import { BGPNeighbor } from '@/components/routing/types'
import { checkIP } from '@/lib/validate'
import { Badge, Button, EmptyState, Sheet, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { Plus, Trash2, Users } from 'lucide-react'
import { useState } from 'react'

type BGPNeighborsPanelShape = {
  neighbors: BGPNeighbor[]
  onChange: (v: BGPNeighbor[]) => void
  prefixListNames: string[]
  routeMapNames: string[]
  bfdProfileNames: string[]
  onDirty: () => void
}

export function BGPNeighborsPanel({
  neighbors, onChange, prefixListNames, routeMapNames, bfdProfileNames, onDirty,
}: BGPNeighborsPanelShape) {
  const [openIdx, setOpenIdx] = useState<number | null>(null)
  const [formDraft, setFormDraft] = useState<BGPNeighbor | null>(null)

  const update = (next: BGPNeighbor[]) => { onChange(next); onDirty() }

  const handleAddNew = () => { setFormDraft(emptyNeighbor()); setOpenIdx(-1) }
  const handleCommitNew = () => {
    if (!formDraft) return
    update([...neighbors, formDraft])
    setOpenIdx(null); setFormDraft(null)
  }
  const handleCloseSheet = () => { setOpenIdx(null); setFormDraft(null) }
  const remove = (idx: number) => {
    update(neighbors.filter((_, i) => i !== idx))
    if (openIdx === idx) handleCloseSheet()
  }

  const isAdding = openIdx === -1
  const openNeighbor = openIdx !== null && openIdx >= 0 ? neighbors[openIdx] : null
  const sheetTitle = isAdding ? 'Add Neighbor' : (openNeighbor?.address || 'Neighbor')

  const canAdd = !!formDraft?.address.trim() && !checkIP(formDraft.address)

  useSectionAction('Add Neighbor…', handleAddNew)

  return (
    <>
      {neighbors.length === 0 ? (
        <EmptyState
          icon={<Users />}
          title="No Neighbors"
          action={<Button variant="suggested" onClick={handleAddNew}><Plus className="h-4 w-4" aria-hidden="true" />Add Neighbor…</Button>}
        />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Address</TableHead>
              <TableHead>Remote AS</TableHead>
              <TableHead priority={2}>BFD</TableHead>
              <TableHead priority={3}>Description</TableHead>
              <TableHead className="w-[1%]" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {neighbors.map((n, idx) => (
              <TableRow
                key={idx}
                onClick={() => setOpenIdx(idx)}
                openLabel={n.address || 'Neighbor'}
                rowMenu={[[{ key: 'remove', label: 'Remove Neighbor', icon: Trash2, destructive: true, onSelect: () => remove(idx) }]]}
              >
                <TableCell data-title className="font-mono">{n.address || <span className="text-muted-foreground">No address</span>}</TableCell>
                <TableCell className="font-mono">AS{n.remote_asn || '?'}</TableCell>
                <TableCell>{n.bfd && <Badge variant="secondary">{n.bfd_profile || 'BFD'}</Badge>}</TableCell>
                <TableCell className="text-muted-foreground">{n.description}</TableCell>
                <TableCell className="w-[1%] whitespace-nowrap text-right">
                  <RowMenu label={`Actions for ${n.address || 'Neighbor'}`} removeLabel="Remove Neighbor" onRemove={() => remove(idx)} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      <Sheet
        open={openIdx !== null}
        onClose={handleCloseSheet}
        title={sheetTitle}
        dirty={isAdding ? undefined : false}
        footer={isAdding && (
          <>
            <Button variant="outline" onClick={handleCloseSheet}>Cancel</Button>
            <Button variant="suggested" onClick={handleCommitNew} disabled={!canAdd}>Add Neighbor</Button>
          </>
        )}
      >
        {openIdx !== null && (isAdding ? formDraft : openNeighbor) && (
          <NeighborForm
            neighbor={isAdding ? formDraft! : openNeighbor!}
            onChange={isAdding ? setFormDraft : (u) => update(neighbors.map((n, i) => i === openIdx ? u : n))}
            prefixListNames={prefixListNames}
            routeMapNames={routeMapNames}
            bfdProfileNames={bfdProfileNames}
            onDirty={onDirty}
          />
        )}
      </Sheet>
    </>
  )
}
