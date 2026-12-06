import { DraftControls } from '@/components/DraftControls'
import type { TypesSystemNic as SystemNic } from '@/api'
import { IfaceCard } from '@/components/interfaces/IfaceCard'
import { IfaceForm } from '@/components/interfaces/IfaceForm'
import { emptyIface, Iface, IfaceMap, IfaceRow, ifaceMatches, matchNic, NEW_KEY } from '@/components/interfaces/shared'
import { api } from '@/lib/client'
import { useDataRefresh } from '@/lib/dataVersion'
import { useFetch } from '@/lib/useFetch'
import { usePageSave } from '@/lib/usePageSave'
import { Button, EmptyState, PageHeader, Pagination, ReloadButton, SearchInput, Segmented, Sheet, Spinner, Table, TableBody, TableHead, TableHeader, TableRow, useMediaQuery, usePagination } from 'cheval-ui'
import { NewButton } from '@/components/ui/NewButton'
import { Network, SearchX } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

type InterfacesShape4 = { table: number }

type InterfacesShape3 = { table: number }

type InterfacesShape2 = { vrrp?: VrrpShape2[] }

type VrrpShape2 = { interface: string }

type InterfacesShape = { vrrp?: VrrpShape[] }

type VrrpShape = { interface: string }

export default function Interfaces() {
  const { data, isLoading, reload } = useFetch<IfaceMap>(() => api.apiConfigSectionGet({ section: 'interfaces' }) as Promise<IfaceMap>)
  const { data: vrfsData } = useFetch<Record<string, InterfacesShape4>>(
    () => api.apiConfigSectionGet({ section: 'vrfs' }) as Promise<Record<string, InterfacesShape3>>
  )
  const { data: nics } = useFetch<SystemNic[]>(() => api.apiSystemNicsGet())
  const { data: haData } = useFetch<InterfacesShape2>(
    () => api.apiConfigSectionGet({ section: 'ha' }) as Promise<InterfacesShape>
  )
  const vrrpIfaces = new Set((haData?.vrrp ?? []).map((v) => v.interface))
  const nicFor = (iface: Iface, name: string) => matchNic(nics ?? [], iface, name)
  const vrfNames = Object.keys(vrfsData ?? {})
  const [entries, setEntries] = useState<IfaceMap | null>(null)
  const [newName, setNewName] = useState('')
  const [view, setView] = useState<'cards' | 'list'>(() => (localStorage.getItem('interfaces-view') === 'list' ? 'list' : 'cards'))
  const [openSheet, setOpenSheet] = useState<string | null>(null)
  const [formDraft, setFormDraft] = useState<Iface | null>(null)
  const [pendingName, setPendingName] = useState<string | null>(null)
  const [query, setQuery] = useState('')
  const phone = useMediaQuery('(max-width: 767px)')
  const { isDirty, markDirty, save, saving, reset } = usePageSave('interfaces')

  useDataRefresh(() => { setEntries(null); reset() })

  const current: IfaceMap = entries ?? data ?? {}

  const saveAll = async () => { await save(current) }

  const resetAll = () => { setEntries(null); reset() }
  const reloadAll = () => { resetAll(); reload(true) }

  const update = (name: string, iface: Iface) => {
    setEntries({ ...current, [name]: iface })
    markDirty()
  }

  const deleteEntry = (name: string) => {
    const next = { ...current }
    delete next[name]
    setEntries(next)
    if (openSheet === name) setOpenSheet(null)
    markDirty()
  }

  const handleAddNew = () => { setFormDraft(emptyIface()); setNewName(''); setOpenSheet(NEW_KEY) }

  const handleCommitNew = () => {
    const n = newName.trim()
    if (!n) { toast.error('Please enter an interface name'); return }
    if (current[n]) { toast.error(`Interface "${n}" already exists`); return }
    setEntries({ ...current, [n]: formDraft ?? emptyIface() })
    markDirty()
    setOpenSheet(null)
    setFormDraft(null)
  }

  const handleCloseSheet = () => {
    if (openSheet && openSheet !== NEW_KEY && pendingName !== null && pendingName.trim() !== openSheet) {
      const n = pendingName.trim()
      if (n && !current[n]) {
        const next: IfaceMap = {}
        for (const [k, v] of Object.entries(current)) {
          next[k === openSheet ? n : k] = v
        }
        setEntries(next)
        markDirty()
      }
    }
    setOpenSheet(null)
    setFormDraft(null)
    setPendingName(null)
  }

  const names = Object.keys(current)
  const parentNames = names.filter((n) => current[n].type !== 'tunnel' && current[n].type !== 'vlan')
  const shown = names.filter((n) => ifaceMatches(query, n, current[n], nicFor(current[n], n)))
  const { page, setPage, totalPages, pageItems, total, pageSize } = usePagination(shown, 12)

  const setViewMode = (v: 'cards' | 'list') => { localStorage.setItem('interfaces-view', v); setView(v) }

  if (isLoading) return <Spinner />

  return (
    <div className="space-y-6">
      <DraftControls isDirty={isDirty} saving={saving} onClick={saveAll} onCancel={reloadAll} />
      <PageHeader
        title="Interfaces"
        action={
          <div className="flex items-center gap-2">
            <SearchInput value={query} onChange={(e) => setQuery(e.target.value)} onClear={() => setQuery('')} placeholder="Name or address" aria-label="Search interfaces" className="w-56" />
            <ReloadButton onClick={reloadAll} />
            <NewButton label="Add Interface…" onClick={handleAddNew} />
          </div>
        }
        compactAction={<NewButton compact label="Add Interface…" onClick={handleAddNew} />}
      />

      {names.length === 0 ? (
        <EmptyState
          className="max-w-2xl mx-auto"
          icon={<Network />}
          title="No Interfaces"
          action={<Button onClick={handleAddNew}>Add Interface…</Button>}
        />
      ) : (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center justify-end gap-2">
            {phone && (
              <SearchInput value={query} onChange={(e) => setQuery(e.target.value)} onClear={() => setQuery('')} placeholder="Name or address" aria-label="Search interfaces" className="min-w-0 flex-1" />
            )}
            <Segmented
              value={view}
              onChange={setViewMode}
              label="View"
              options={[{ value: 'cards', label: 'Cards' }, { value: 'list', label: 'List' }]}
            />
          </div>
          {shown.length === 0 ? (
            <EmptyState icon={<SearchX />} title="No Matching Interfaces" message={`Nothing matches “${query.trim()}”`} />
          ) : view === 'cards' ? (
            <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
              {pageItems.map((name) => (
                <IfaceCard
                  key={name}
                  name={name}
                  iface={current[name]}
                  nic={nicFor(current[name], name)}
                  hasVrrp={vrrpIfaces.has(name)}
                  onEdit={() => { setOpenSheet(name); setPendingName(name) }}
                  onDelete={() => deleteEntry(name)}
                />
              ))}
            </div>
          ) : (
            <Table inset>
              <TableHeader>
                <TableRow>
                  <TableHead>Name</TableHead>
                  <TableHead priority={3}>Device</TableHead>
                  <TableHead priority={2}>Type</TableHead>
                  <TableHead>Addresses</TableHead>
                  <TableHead priority={2}>VRF</TableHead>
                  <TableHead className="w-[1%]"><span className="sr-only">Actions</span></TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {pageItems.map((name) => (
                  <IfaceRow
                    key={name}
                    name={name}
                    iface={current[name]}
                    nic={nicFor(current[name], name)}
                    onEdit={() => { setOpenSheet(name); setPendingName(name) }}
                    onDelete={() => deleteEntry(name)}
                  />
                ))}
              </TableBody>
            </Table>
          )}
        </div>
      )}

      <Pagination page={page} totalPages={totalPages} total={total} pageSize={pageSize} onPage={setPage} unit="interfaces" />

      <Sheet
        open={!!openSheet}
        onClose={handleCloseSheet}
        dirty={openSheet === NEW_KEY ? undefined : false}
        title={openSheet === NEW_KEY ? 'New Interface' : (pendingName ?? openSheet ?? '')}
        footer={openSheet === NEW_KEY ? (
          <>
            <Button onClick={handleCloseSheet}>Cancel</Button>
            <Button variant="suggested" onClick={handleCommitNew}>Add Interface</Button>
          </>
        ) : undefined}
      >
        {openSheet && (openSheet === NEW_KEY ? formDraft : current[openSheet]) && (
          <IfaceForm
            name={openSheet === NEW_KEY ? newName : (pendingName ?? openSheet ?? '')}
            iface={openSheet === NEW_KEY ? formDraft! : current[openSheet]}
            vrfNames={vrfNames}
            transports={Object.entries(current).filter(([, item]) => item.type === 'vxlan-bridge').map(([key]) => key)}
            parents={parentNames}
            nics={nics ?? []}
            onChange={openSheet === NEW_KEY ? setFormDraft : (u) => update(openSheet, u)}
            onNameChange={openSheet === NEW_KEY ? setNewName : setPendingName}
          />
        )}
      </Sheet>
    </div>
  )
}
