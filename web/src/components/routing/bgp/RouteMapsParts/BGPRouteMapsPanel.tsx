import type { RenderImportedRouteMap } from '@/api'
import { RouteMapForm, RouteMapRow } from '@/components/routing/bgp/RouteMaps'
import { fromRecord, newId, toRecord } from '@/components/routing/shared'
import { RouteMapEntry } from '@/components/routing/types'
import { ImportedRouteMapDialog } from '@/components/routing/bgp/RouteMapsParts/ImportedRouteMapDialog'
import { api } from '@/lib/client'
import { useFetch } from '@/lib/useFetch'
import { useSectionAction } from '@/components/routing/sectionAction'
import { Badge, Button, Dialog, EmptyState, EntryRow, Row, Sheet, SwitchRow, PreferencesGroup } from 'cheval-ui'
import { Plus, Signpost, Trash2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'

type BGPRouteMapsPanelShape = {
  routeMaps: Record<string, RouteMapEntry[]>
  onChange: (v: Record<string, RouteMapEntry[]>) => void
  shared: string[]
  onSharedChange: (v: string[]) => void
  prefixListNames: string[]
  onDirty: () => void
}

export function BGPRouteMapsPanel({
  routeMaps, onChange, shared, onSharedChange, prefixListNames, onDirty,
}: BGPRouteMapsPanelShape) {
  const toggleShared = (name: string, on: boolean) => {
    onSharedChange(on ? [...new Set([...shared, name])] : shared.filter((n) => n !== name))
    onDirty()
  }
  const { data: imported } = useFetch(() => api.apiFriendsBgpPoliciesGet())
  const importedMaps = imported?.route_maps ?? []
  const changeCallbacks = useRef({ onChange, onDirty })
  useEffect(() => { changeCallbacks.current = { onChange, onDirty } }, [onChange, onDirty])
  const [local, setLocal] = useState<Record<string, RouteMapRow[]>>(() =>
    Object.fromEntries(
      Object.entries(routeMaps).map(([name, entries]) => [
        name,
        entries.map((e) => ({
          _id: newId(),
          seq: e.seq,
          action: e.action,
          match: fromRecord(e.match),
          set: fromRecord(e.set),
          call: e.call ?? '',
          on_match: e.on_match ?? '',
          continue: e.continue ?? 0,
        })),
      ])
    )
  )
  const [newName, setNewName] = useState('')
  const [creating, setCreating] = useState(false)
  const [openName, setOpenName] = useState<string | null>(null)
  const [importedOpen, setImportedOpen] = useState<RenderImportedRouteMap | null>(null)
  const firstRun = useRef(true)

  useEffect(() => {
    if (firstRun.current) { firstRun.current = false; return }
    changeCallbacks.current.onChange(
      Object.fromEntries(
        Object.entries(local).map(([name, rows]) => [
          name,
          rows.map(({ _id: _, match, set, call, on_match, continue: cont, ...rest }) => ({
            ...rest,
            match: toRecord(match),
            set: toRecord(set),
            ...(call ? { call } : {}),
            ...(on_match ? { on_match } : {}),
            ...(cont ? { continue: cont } : {}),
          } as RouteMapEntry)),
        ])
      )
    )
    changeCallbacks.current.onDirty()
  }, [local])

  const addMap = () => {
    const name = newName.trim().toUpperCase()
    if (!name || name in local) return
    setLocal((p) => ({ ...p, [name]: [] }))
    setNewName('')
    setCreating(false)
    setOpenName(name)
  }
  const startCreate = () => { setNewName(''); setCreating(true) }

  const deleteMap = (name: string) => {
    setLocal((p) => { const next = { ...p }; delete next[name]; return next })
    if (shared.includes(name)) onSharedChange(shared.filter((n) => n !== name))
  }

  const setRows = (name: string, rows: RouteMapRow[]) =>
    setLocal((p) => ({ ...p, [name]: rows }))

  const names = Object.keys(local)

  const trimmedName = newName.trim().toUpperCase()
  const nameError = trimmedName in local ? 'A route map with this name exists' : null

  useSectionAction('Add Route Map…', startCreate)

  return (
    <div className="space-y-6">
      {names.length === 0 ? (
        <EmptyState
          icon={<Signpost />}
          title="No Route Maps"
          action={<Button variant="suggested" onClick={startCreate}><Plus className="h-4 w-4" aria-hidden="true" />Add Route Map…</Button>}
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
                  [{ key: 'delete', label: 'Delete Route Map', icon: Trash2, destructive: true, onSelect: () => deleteMap(name) }],
                ]}
              >
                {isShared && <Badge variant="secondary">Shared</Badge>}
              </Row>
            )
          })}
        </PreferencesGroup>
      )}

      {importedMaps.length > 0 && (
        <PreferencesGroup title="Imported From Friends" description="Read-only, edit them on the friend that shares them">
          {importedMaps.map((rm) => (
            <Row
              key={rm.name}
              onClick={() => setImportedOpen(rm)}
              title={(
                <span className="flex items-center gap-2">
                  <span className="font-mono">{rm.name}</span>
                  {rm.shared
                    ? <Badge variant="secondary">Shared</Badge>
                    : <Badge variant="outline">{rm.sources.join(', ')}</Badge>}
                </span>
              )}
              subtitle={`${rm.entries.length} ${rm.entries.length === 1 ? 'entry' : 'entries'}${rm.shared ? ` · from ${rm.sources.join(', ')}` : ''}`}
            />
          ))}
        </PreferencesGroup>
      )}

      {importedOpen && <ImportedRouteMapDialog map={importedOpen} onClose={() => setImportedOpen(null)} />}

      <Dialog
        open={creating}
        onClose={() => setCreating(false)}
        title="Add Route Map"
        size="sm"
        footer={(
          <>
            <Button variant="outline" onClick={() => setCreating(false)}>Cancel</Button>
            <Button variant="suggested" onClick={addMap} disabled={!trimmedName || !!nameError}>Add Route Map</Button>
          </>
        )}
      >
        <PreferencesGroup>
          <EntryRow
            title="Name"
            autoFocus
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
            onKeyDown={(e) => e.key === 'Enter' && addMap()}
            placeholder="RM-IN"
            error={nameError}
            className="font-mono"
          />
        </PreferencesGroup>
      </Dialog>

      <Sheet open={openName !== null} onClose={() => setOpenName(null)} title={openName ? `Route Map ${openName}` : 'Route Map'} dirty={false}>
        {openName !== null && local[openName] && (
          <div className="space-y-6">
            <PreferencesGroup>
              <SwitchRow title="Share With Friends" checked={shared.includes(openName)} onCheckedChange={(v) => toggleShared(openName, v)} />
            </PreferencesGroup>
            <RouteMapForm
              rows={local[openName]}
              onChange={(rows) => setRows(openName, rows)}
              prefixListNames={prefixListNames}
              callTargets={names.filter((n) => n !== openName)}
            />
          </div>
        )}
      </Sheet>
    </div>
  )
}
