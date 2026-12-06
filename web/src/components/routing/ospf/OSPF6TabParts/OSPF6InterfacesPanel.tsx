import { ExtraDirectives } from '@/components/ExtraDirectives'
import { OSPF6IfaceRow } from '@/components/routing/ospf/OSPF6Tab'
import { newId } from '@/components/routing/shared'
import { OSPF6InterfaceConfig, OSPF_NETWORK_TYPES } from '@/components/routing/types'
import { NumberRow } from '@/components/ui/NumberRow'
import { SelectRow } from '@/components/ui/SelectRow'
import { Button, EmptyState, PreferencesGroup, Sheet, SwitchRow , Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { Network, Plus, Trash2 } from 'lucide-react'
import { RowMenu } from '@/components/routing/RowMenu'
import { useSectionAction } from '@/components/routing/sectionAction'
import { useEffect, useRef, useState } from 'react'

type OSPF6InterfacesPanelShape = {
  interfaces: Record<string, OSPF6InterfaceConfig>
  onChange: (v: Record<string, OSPF6InterfaceConfig>) => void
  ifaceNames: string[]; areaIds: string[]; onDirty: () => void
}

export function OSPF6InterfacesPanel({ interfaces, onChange, ifaceNames, areaIds, onDirty }: OSPF6InterfacesPanelShape) {
  const changeCallbacks = useRef({ onChange, onDirty })
  useEffect(() => { changeCallbacks.current = { onChange, onDirty } }, [onChange, onDirty])
  const [rows, setRows] = useState<OSPF6IfaceRow[]>(() =>
    Object.entries(interfaces).map(([name, cfg]) => ({ ...cfg, name, _rowId: newId() }))
  )
  const [openRowId, setOpenRowId] = useState<number | null>(null)
  const firstRun = useRef(true)
  useEffect(() => {
    if (firstRun.current) { firstRun.current = false; return }
    const result: Record<string, OSPF6InterfaceConfig> = {}
    for (const { _rowId: _, name, ...cfg } of rows) { if (name) result[name] = cfg }
    changeCallbacks.current.onChange(result); changeCallbacks.current.onDirty()
  }, [rows])
  const add = () => { const id = newId(); setRows((p) => [...p, { _rowId: id, name: '' }]); setOpenRowId(id) }
  const remove = (id: number) => { setRows((p) => p.filter((r) => r._rowId !== id)); if (openRowId === id) setOpenRowId(null) }
  const upd = (id: number, patch: Partial<OSPF6IfaceRow>) => setRows((p) => p.map((r) => (r._rowId === id ? { ...r, ...patch } : r)))
  const openRow = rows.find((row) => row._rowId === openRowId) ?? null
  const addButton = <Button variant="suggested" onClick={add}><Plus className="h-4 w-4" aria-hidden="true" />Add Interface…</Button>

  useSectionAction('Add Interface…', add)

  return (
    <div className="space-y-6">
      {rows.length === 0 ? (
        <EmptyState icon={<Network />} title="No Interfaces" action={addButton} />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Interface</TableHead>
              <TableHead>Area</TableHead>
              <TableHead priority={2}>Cost</TableHead>
              <TableHead className="w-[1%]" />
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((row) => (
              <TableRow
                key={row._rowId}
                onClick={() => setOpenRowId(row._rowId)}
                openLabel={row.name || 'New interface'}
                rowMenu={[[{ key: 'remove', label: 'Remove Interface', icon: Trash2, destructive: true, onSelect: () => remove(row._rowId) }]]}
              >
                <TableCell data-title className="font-mono">{row.name || <span className="text-muted-foreground">New interface</span>}</TableCell>
                <TableCell className="font-mono">{row.area || <span className="text-muted-foreground">-</span>}</TableCell>
                <TableCell className="font-mono">{row.cost || <span className="text-muted-foreground">auto</span>}</TableCell>
                <TableCell className="w-[1%] whitespace-nowrap text-right">
                  <RowMenu label={`Actions for ${row.name || 'New interface'}`} removeLabel="Remove Interface" onRemove={() => remove(row._rowId)} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      <Sheet open={openRow !== null} onClose={() => setOpenRowId(null)} title={openRow?.name || 'OSPFv3 Interface'} dirty={false}>
        {openRow && (
          <div className="space-y-6">
            <PreferencesGroup>
              <SelectRow title="Interface" value={openRow.name} onChange={(v) => upd(openRow._rowId, { name: v ?? '' })} options={ifaceNames} placeholder="Select interface" />
              <SelectRow title="Area" value={openRow.area} onChange={(v) => upd(openRow._rowId, { area: v ?? '' })} options={areaIds} noneLabel="None" />
              <NumberRow title="Cost" value={openRow.cost} onChange={(v) => upd(openRow._rowId, { cost: v })} placeholder="auto" />
              <SelectRow title="Network Type" value={openRow.network_type} onChange={(v) => upd(openRow._rowId, { network_type: v })} options={OSPF_NETWORK_TYPES} noneLabel="default" />
              <NumberRow title="Priority" value={openRow.priority} onChange={(v) => upd(openRow._rowId, { priority: v })} placeholder="1" />
            </PreferencesGroup>
            <PreferencesGroup title="Timers">
              <NumberRow title="Hello Interval (s)" value={openRow.hello_interval} onChange={(v) => upd(openRow._rowId, { hello_interval: v })} placeholder="10" />
              <NumberRow title="Dead Interval (s)" value={openRow.dead_interval} onChange={(v) => upd(openRow._rowId, { dead_interval: v })} placeholder="40" />
              <NumberRow title="Retransmit Interval (s)" value={openRow.retransmit_interval} onChange={(v) => upd(openRow._rowId, { retransmit_interval: v })} placeholder="5" />
              <NumberRow title="Transmit Delay (s)" value={openRow.transmit_delay} onChange={(v) => upd(openRow._rowId, { transmit_delay: v })} placeholder="1" />
            </PreferencesGroup>
            <PreferencesGroup>
              <SwitchRow title="MTU Ignore" checked={!!openRow.mtu_ignore} onCheckedChange={(v) => upd(openRow._rowId, { mtu_ignore: v || undefined })} />
              <SwitchRow title="BFD" checked={!!openRow.bfd} onCheckedChange={(v) => upd(openRow._rowId, { bfd: v || undefined })} />
            </PreferencesGroup>
            <ExtraDirectives label="Additional Directives (ipv6 ospf6)" values={openRow.extra} onChange={(v) => upd(openRow._rowId, { extra: v })} placeholder="ipv6 ospf6 instance-id 1" />
          </div>
        )}
      </Sheet>
    </div>
  )
}
