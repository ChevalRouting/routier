import { PREFIX_PRESETS, PrefixListRow } from '@/components/routing/bgp/PrefixLists'
import { newId } from '@/components/routing/shared'
import { PrefixEntry } from '@/components/routing/types'
import { RowMenu } from '@/components/routing/RowMenu'
import { Button, Input, MenuButton, NumberInput, PreferencesGroup, Row, Select, SelectContent, SelectItem, SelectTrigger, SelectValue, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { Plus, Trash2 } from 'lucide-react'

type PrefixListFormShape = {
  rows: PrefixListRow[]
  onChange: (v: PrefixListRow[]) => void
}

export function PrefixListForm({
  rows, onChange,
}: PrefixListFormShape) {
  const nextSeq = () => rows.reduce((m, r) => Math.max(m, r.seq), 0) + 10
  const upd = (id: number, patch: Partial<PrefixListRow>) =>
    onChange(rows.map((r) => (r._id === id ? { ...r, ...patch } : r)))
  const del = (id: number) => onChange(rows.filter((r) => r._id !== id))
  const addEntry = () => onChange([...rows, { _id: newId(), seq: nextSeq(), action: 'permit', prefix: '' }])
  const applyPreset = (entries: Omit<PrefixEntry, 'seq'>[]) => {
    let seq = nextSeq()
    onChange([...rows, ...entries.map((e) => ({ ...e, _id: newId(), seq: (seq += 10) - 10 }))])
  }

  return (
    <TableGroup
      title="Entries"
      header={(
        <>
          <MenuButton
            label="Add From Preset"
            sections={[PREFIX_PRESETS.map((p) => ({ key: p.label, label: `${p.label} (${p.desc})`, onSelect: () => applyPreset(p.entries) }))]}
            className="h-[var(--control-height-sm)] px-2"
          >
            Add From Preset
          </MenuButton>
          <Button variant="ghost" size="sm" onClick={addEntry}>
            <Plus className="h-4 w-4" aria-hidden="true" />Add Entry
          </Button>
        </>
      )}
    >
      {rows.length === 0 ? (
        <PreferencesGroup>
          <Row title={<span className="text-muted-foreground">No entries</span>} />
        </PreferencesGroup>
      ) : (
        <Table cards={false}>
          <TableHeader>
            <TableRow>
              <TableHead className="w-20">Seq</TableHead>
              <TableHead className="w-28">Action</TableHead>
              <TableHead>Prefix</TableHead>
              <TableHead className="w-20">GE</TableHead>
              <TableHead className="w-20">LE</TableHead>
              <TableHead className="w-[1%]" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {[...rows].sort((a, b) => a.seq - b.seq).map((row) => (
              <TableRow key={row._id} rowMenu={[[{ key: 'remove', label: 'Remove Entry', icon: Trash2, destructive: true, onSelect: () => del(row._id) }]]}>
                <TableCell>
                  <NumberInput
                    value={row.seq || undefined}
                    onChange={(v) => upd(row._id, { seq: v ?? 0 })}
                    aria-label="Sequence"
                    className="w-16 font-mono"
                  />
                </TableCell>
                <TableCell>
                  <Select value={row.action} onValueChange={(v) => upd(row._id, { action: v as 'permit' | 'deny' })}>
                    <SelectTrigger aria-label="Action" className="w-24 font-mono"><SelectValue /></SelectTrigger>
                    <SelectContent>
                      <SelectItem value="permit">permit</SelectItem>
                      <SelectItem value="deny">deny</SelectItem>
                    </SelectContent>
                  </Select>
                </TableCell>
                <TableCell>
                  <Input
                    value={row.prefix}
                    onChange={(e) => upd(row._id, { prefix: e.target.value })}
                    placeholder="10.0.0.0/8 or any"
                    aria-label="Prefix"
                    className="font-mono"
                  />
                </TableCell>
                <TableCell>
                  <NumberInput
                    value={row.ge || undefined}
                    onChange={(v) => upd(row._id, { ge: v })}
                    placeholder="–"
                    aria-label="Minimum Length"
                    className="w-16 font-mono"
                  />
                </TableCell>
                <TableCell>
                  <NumberInput
                    value={row.le || undefined}
                    onChange={(v) => upd(row._id, { le: v })}
                    placeholder="–"
                    aria-label="Maximum Length"
                    className="w-16 font-mono"
                  />
                </TableCell>
                <TableCell className="w-[1%] whitespace-nowrap text-right">
                  <RowMenu label="Entry Actions" removeLabel="Remove Entry" onRemove={() => del(row._id)} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </TableGroup>
  )
}
