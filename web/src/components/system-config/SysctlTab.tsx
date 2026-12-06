import { OnStateChange, SysctlEntry, parseEntries, toRecord } from '@/components/system-config/shared'
import { AutocompleteInput, type AutocompleteOption } from '@/components/ui/AutocompleteInput'
import { api } from '@/lib/client'
import { useFetch } from '@/lib/useFetch'
import { usePageSave } from '@/lib/usePageSave'
import { Button, EmptyState, KeyValueEditor, Spinner } from 'cheval-ui'
import { SlidersHorizontal } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'

type SysctlTabShape = { onStateChange: OnStateChange }

export function SysctlTab({ onStateChange }: SysctlTabShape) {
  const { data, isLoading } = useFetch(() => api.apiConfigSectionGet({ section: 'sysctl' }))
  const [entries, setEntries] = useState<SysctlEntry[] | null>(null)
  const { isDirty, markDirty, save, saving } = usePageSave('sysctl')
  const { data: available } = useFetch(() => api.apiSystemSysctlGet())

  const currentValues = useMemo(() => new Map((available ?? []).map((p) => [p.key, p.value])), [available])
  const options = useMemo<AutocompleteOption[]>(
    () => (available ?? []).map((p) => ({ value: p.key, label: p.key, meta: p.value.length > 24 ? `${p.value.slice(0, 24)}…` : p.value })),
    [available],
  )

  const parsed = useMemo(() => parseEntries(data), [data])
  const current = entries ?? parsed

  const handleSave = useCallback(() => save(toRecord(current)), [save, current])
  useEffect(() => { onStateChange({ isDirty, saving, save: handleSave }) }, [isDirty, saving, handleSave, onStateChange])

  const handleEntries = (next: SysctlEntry[]) => {
    setEntries(next.map((entry, index) => {
      const before = current[index]
      return before && before.key !== entry.key && !entry.value ? { ...entry, value: currentValues.get(entry.key) ?? '' } : entry
    }))
    markDirty()
  }
  const handleAdd = () => { setEntries([...current, { key: '', value: '' }]); markDirty() }

  if (isLoading) return <Spinner />

  if (current.length === 0) {
    return <EmptyState icon={<SlidersHorizontal />} title="No Parameters" action={<Button onClick={handleAdd}>Add Parameter</Button>} />
  }

  return (
    <KeyValueEditor
      title="Parameters"
      description="Written to /etc/sysctl.d/99-routier.conf on apply"
      entries={current}
      onChange={handleEntries}
      keyLabel="Parameter"
      valueLabel="Value"
      valuePlaceholder={(entry) => currentValues.get(entry.key) ?? '1'}
      addLabel="Add Parameter"
      renderKey={(entry, setKey) => (
        <AutocompleteInput
          value={entry.key}
          options={options}
          onChange={setKey}
          placeholder="net.ipv4.ip_forward"
          emptyMessage="No matching parameter"
          popupMinWidth={360}
          className="font-mono"
          inputProps={{ 'aria-label': 'Parameter' }}
        />
      )}
    />
  )
}
