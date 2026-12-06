import type { RenderImportedPrefixList } from '@/api'
import { PrefixListForm, PrefixListRow } from '@/components/routing/bgp/PrefixLists'
import { newId } from '@/components/routing/shared'
import { PrefixEntry } from '@/components/routing/types'
import { ImportedPrefixListDialog } from '@/components/routing/bgp/PrefixListsParts/ImportedPrefixListDialog'
import { api } from '@/lib/client'
import { useFetch } from '@/lib/useFetch'
import { useSectionAction } from '@/components/routing/sectionAction'
import { Badge, Button, Dialog, EmptyState, EntryRow, Row, Sheet, SwitchRow, PreferencesGroup } from 'cheval-ui'
import { NewButton } from '@/components/ui/NewButton'
import { ListFilter, Trash2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'

type BGPPrefixListsPanelShape = {
  prefixLists: Record<string, PrefixEntry[]>
  onChange: (v: Record<string, PrefixEntry[]>) => void
  shared: string[]
  onSharedChange: (v: string[]) => void
  onDirty: () => void
}

export function BGPPrefixListsPanel({
  prefixLists, onChange, shared, onSharedChange, onDirty,
}: BGPPrefixListsPanelShape) {
  const toggleShared = (name: string, on: boolean) => {
    onSharedChange(on ? [...new Set([...shared, name])] : shared.filter((n) => n !== name))
    onDirty()
  }
  const { data: imported } = useFetch(() => api.apiFriendsBgpPoliciesGet())
  const importedLists = imported?.prefix_lists ?? []
  const changeCallbacks = useRef({ onChange, onDirty })
  useEffect(() => { changeCallbacks.current = { onChange, onDirty } }, [onChange, onDirty])
  const [local, setLocal] = useState<Record<string, PrefixListRow[]>>(() =>
    Object.fromEntries(
      Object.entries(prefixLists).map(([name, entries]) => [
        name,
        entries.map((e) => ({ ...e, _id: newId() })),
      ])
    )
  )
  const [newName, setNewName] = useState('')
  const [creating, setCreating] = useState(false)
  const [openName, setOpenName] = useState<string | null>(null)
  const [importedOpen, setImportedOpen] = useState<RenderImportedPrefixList | null>(null)
  const firstRun = useRef(true)

  useEffect(() => {
    if (firstRun.current) { firstRun.current = false; return }
    changeCallbacks.current.onChange(
      Object.fromEntries(
        Object.entries(local).map(([name, rows]) => [
          name,
          rows.map(({ _id: _, ...rest }) => rest as PrefixEntry),
        ])
      )
    )
    changeCallbacks.current.onDirty()
  }, [local])

  const addList = () => {
    const name = newName.trim().toUpperCase()
    if (!name || name in local) return
    setLocal((p) => ({ ...p, [name]: [] }))
    setNewName('')
    setCreating(false)
    setOpenName(name)
  }
  const startCreate = () => { setNewName(''); setCreating(true) }

  const deleteList = (name: string) => {
    setLocal((p) => { const next = { ...p }; delete next[name]; return next })
    if (shared.includes(name)) onSharedChange(shared.filter((n) => n !== name))
  }

  const setRows = (name: string, rows: PrefixListRow[]) =>
    setLocal((p) => ({ ...p, [name]: rows }))

  const names = Object.keys(local)

  const trimmedName = newName.trim().toUpperCase()
  const nameError = trimmedName in local ? 'A prefix list with this name exists' : null

  useSectionAction('Add Prefix List…', startCreate)

  return (
    <div className="space-y-6">
      {names.length === 0 ? (
        <EmptyState
          icon={<ListFilter />}
          title="No Prefix Lists"
          action={<NewButton label="Add Prefix List…" onClick={startCreate} />}
        />
      ) : (
        <PreferencesGroup>
          {names.map((name) => {
            const rows = local[name]
            const isShared = shared.includes(name)
            return (
              <Row
                key={name}
                onClick={() => setOpenName(name)}
                title={<span className="font-mono">{name}</span>}
                subtitle={`${rows.length} ${rows.length === 1 ? 'entry' : 'entries'}`}
                menu={[
                  [{ key: 'shared', label: 'Share With Friends', checked: isShared, onSelect: () => toggleShared(name, !isShared) }],
                  [{ key: 'delete', label: 'Delete Prefix List', icon: Trash2, destructive: true, onSelect: () => deleteList(name) }],
                ]}
              >
                {isShared && <Badge variant="secondary">Shared</Badge>}
              </Row>
            )
          })}
        </PreferencesGroup>
      )}

      {importedLists.length > 0 && (
        <PreferencesGroup title="Imported From Friends" description="Read-only, edit them on the friend that shares them">
          {importedLists.map((pl) => (
            <Row
              key={pl.name}
              onClick={() => setImportedOpen(pl)}
              title={(
                <span className="flex items-center gap-2">
                  <span className="font-mono">{pl.name}</span>
                  {pl.shared
                    ? <Badge variant="secondary">Shared</Badge>
                    : <Badge variant="outline">{pl.sources.join(', ')}</Badge>}
                </span>
              )}
              subtitle={`${pl.entries.length} ${pl.entries.length === 1 ? 'entry' : 'entries'}${pl.shared ? ` · from ${pl.sources.join(', ')}` : ''}`}
            />
          ))}
        </PreferencesGroup>
      )}

      {importedOpen && <ImportedPrefixListDialog list={importedOpen} onClose={() => setImportedOpen(null)} />}

      <Dialog
        open={creating}
        onClose={() => setCreating(false)}
        title="Add Prefix List"
        size="sm"
        footer={(
          <>
            <Button variant="outline" onClick={() => setCreating(false)}>Cancel</Button>
            <Button variant="suggested" onClick={addList} disabled={!trimmedName || !!nameError}>Add Prefix List</Button>
          </>
        )}
      >
        <PreferencesGroup>
          <EntryRow
            title="Name"
            autoFocus
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && addList()}
            placeholder="MY-LIST-IN"
            error={nameError}
            className="font-mono"
          />
        </PreferencesGroup>
      </Dialog>

      <Sheet open={openName !== null} onClose={() => setOpenName(null)} title={openName ? `Prefix List ${openName}` : 'Prefix List'} dirty={false} className="max-w-2xl">
        {openName !== null && local[openName] && (
          <div className="space-y-6">
            <PreferencesGroup>
              <SwitchRow title="Share With Friends" checked={shared.includes(openName)} onCheckedChange={(v) => toggleShared(openName, v)} />
            </PreferencesGroup>
            <PrefixListForm rows={local[openName]} onChange={(rows) => setRows(openName, rows)} />
          </div>
        )}
      </Sheet>
    </div>
  )
}
