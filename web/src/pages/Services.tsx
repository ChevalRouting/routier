import { DraftControls } from '@/components/DraftControls'
import { ServiceForm } from '@/components/services/ServiceForm'
import { buildPayload, ConfigFileRow, defaultService, NEW_KEY, newConfigFileId, ServiceConfig, ServiceRow, ServicesMap } from '@/components/services/shared'
import { api } from '@/lib/client'
import { useDataRefresh } from '@/lib/dataVersion'
import { useFetch } from '@/lib/useFetch'
import { usePageSave } from '@/lib/usePageSave'
import { Button, EmptyState, PageHeader, Pagination, ReloadButton, Sheet, Spinner, usePagination, PreferencesGroup } from 'cheval-ui'
import { Server } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { toast } from 'sonner'

type ServicesShape = { embedded?: boolean; onActionChange?: (a: React.ReactNode) => void }

export default function Services({ embedded = false, onActionChange }: ServicesShape = {}) {
  const { data, isLoading, reload } = useFetch<ServicesMap>(
    () => api.apiConfigSectionGet({ section: 'services' }) as Promise<ServicesMap>
  )
  const [services, setServices] = useState<ServicesMap | null>(null)
  const [configRows, setConfigRows] = useState<Record<string, ConfigFileRow[]>>({})
  const [newName, setNewName] = useState('')
  const [openSheet, setOpenSheet] = useState<string | null>(null)
  const [formDraft, setFormDraft] = useState<ServiceConfig | null>(null)
  const [formDraftRows, setFormDraftRows] = useState<ConfigFileRow[]>([])
  const { isDirty, markDirty, save, saving, reset } = usePageSave('services')

  useDataRefresh(() => { setServices(null); setConfigRows({}); reset() })

  useEffect(() => {
    if (data && services === null) {
      setServices(data)
      const rows: Record<string, ConfigFileRow[]> = {}
      for (const [name, svc] of Object.entries(data)) {
        rows[name] = (svc.configs ?? []).map((c) => ({ ...c, id: newConfigFileId() }))
      }
      setConfigRows(rows)
    }
  }, [data, services])

  const current: ServicesMap = services ?? (data as ServicesMap | null) ?? {}

  const updateService = (name: string, patch: Partial<ServiceConfig>) => {
    setServices({ ...current, [name]: { ...current[name], ...patch } }); markDirty()
  }
  const updateRows = (name: string, rows: ConfigFileRow[]) => {
    setConfigRows({ ...configRows, [name]: rows }); markDirty()
  }

  const deleteService = (name: string) => {
    const nextSvc = { ...current }; delete nextSvc[name]
    const nextRows = { ...configRows }; delete nextRows[name]
    setServices(nextSvc); setConfigRows(nextRows)
    if (openSheet === name) setOpenSheet(null)
    markDirty()
  }

  const handleAddNew = () => {
    setFormDraft(defaultService()); setFormDraftRows([]); setNewName(''); setOpenSheet(NEW_KEY)
  }

  const handleCommitNew = () => {
    const n = newName.trim()
    if (!n) { toast.error('Please enter a service name'); return }
    if (current[n]) { toast.error(`Service "${n}" already exists`); return }
    setServices({ ...current, [n]: formDraft ?? defaultService() })
    setConfigRows({ ...configRows, [n]: formDraftRows })
    markDirty(); setOpenSheet(null); setFormDraft(null)
  }

  const handleCloseSheet = () => { setOpenSheet(null); setFormDraft(null) }

  const names = Object.keys(current)
  const { page, setPage, totalPages, pageItems, total, pageSize } = usePagination(names, 12)

  const actions = useMemo(() => {
    const payload = buildPayload(services ?? data ?? {}, configRows)
    const refresh = () => { setServices(null); reset(); reload(true) }
    const addNew = () => { setFormDraft(defaultService()); setFormDraftRows([]); setNewName(''); setOpenSheet(NEW_KEY) }
    return (
      <div className="flex items-center gap-2">
        <DraftControls isDirty={isDirty} saving={saving} onClick={() => save(payload)} onCancel={refresh} />
        <ReloadButton onClick={refresh} />
        <Button variant="suggested" onClick={addNew}>Add Service…</Button>
      </div>
    )
  }, [services, data, configRows, isDirty, saving, save, reset, reload])

  useEffect(() => { onActionChange?.(actions) }, [actions, onActionChange])
  useEffect(() => () => onActionChange?.(null), [onActionChange])

  if (isLoading) return <Spinner />

  return (
    <div className="space-y-6">
      {!embedded && <PageHeader title="Services" action={actions} />}
      {embedded && !onActionChange && actions}

      {names.length === 0 ? (
        <div className="w-full max-w-2xl mx-auto">
          <EmptyState
            icon={<Server />}
            title="No Services"
            action={<Button variant="suggested" onClick={handleAddNew}>Add Service…</Button>}
          />
        </div>
      ) : (
        <PreferencesGroup title="Services">
          {pageItems.map((name) => (
            <ServiceRow
              key={name}
              name={name}
              service={current[name]}
              configCount={(configRows[name] ?? []).length}
              onEdit={() => setOpenSheet(name)}
              onDelete={() => deleteService(name)}
            />
          ))}
        </PreferencesGroup>
      )}

      <Pagination page={page} totalPages={totalPages} total={total} pageSize={pageSize} onPage={setPage} unit="services" />

      <Sheet
        open={!!openSheet}
        onClose={handleCloseSheet}
        title={openSheet === NEW_KEY ? 'New Service' : (openSheet ?? '')}
        inspector={openSheet !== NEW_KEY}
        dirty={openSheet === NEW_KEY ? undefined : false}
        footer={openSheet === NEW_KEY ? (
          <>
            <Button variant="outline" onClick={handleCloseSheet}>Cancel</Button>
            <Button variant="suggested" onClick={handleCommitNew}>Add Service</Button>
          </>
        ) : undefined}
      >
        {openSheet && (openSheet === NEW_KEY ? formDraft : current[openSheet]) && (
          <ServiceForm
            service={openSheet === NEW_KEY ? formDraft! : current[openSheet]}
            rows={openSheet === NEW_KEY ? formDraftRows : (configRows[openSheet] ?? [])}
            onServiceChange={openSheet === NEW_KEY ? setFormDraft : (s) => updateService(openSheet, s)}
            onRowsChange={openSheet === NEW_KEY ? setFormDraftRows : (r) => updateRows(openSheet, r)}
            nameInput={openSheet === NEW_KEY ? newName : undefined}
            onNameChange={openSheet === NEW_KEY ? setNewName : undefined}
          />
        )}
      </Sheet>
    </div>
  )
}
