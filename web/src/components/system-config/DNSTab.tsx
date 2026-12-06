import { DNSConfig, OnStateChange } from '@/components/system-config/shared'
import { api } from '@/lib/client'
import { useDataRefresh } from '@/lib/dataVersion'
import { useFetch } from '@/lib/useFetch'
import { usePageSave } from '@/lib/usePageSave'
import { checkIP } from '@/lib/validate'
import { ComboRow, PreferencesGroup, Spinner, TagInput } from 'cheval-ui'
import { useCallback, useEffect, useState } from 'react'

type DNSTabShape = { onStateChange: OnStateChange }

export function DNSTab({ onStateChange }: DNSTabShape) {
  const { data, isLoading } = useFetch<DNSConfig>(() => api.apiConfigSectionGet({ section: 'dns' }) as Promise<DNSConfig>)
  const [nameservers, setNameservers] = useState<string[]>([])
  const [search, setSearch] = useState<string[]>([])
  const [initialized, setInitialized] = useState(false)
  const { isDirty, markDirty, save, saving } = usePageSave('dns')
  useDataRefresh(() => setInitialized(false))

  useEffect(() => {
    if (data && !initialized) { setNameservers(data.nameservers ?? []); setSearch(data.search ?? []); setInitialized(true) }
  }, [data, initialized])

  const handleSave = useCallback(() => save({ nameservers, search }), [save, nameservers, search])
  useEffect(() => { onStateChange({ isDirty, saving, save: handleSave }) }, [isDirty, saving, handleSave, onStateChange])

  if (isLoading) return <Spinner />

  return (
    <div className="max-w-3xl space-y-6">
      <PreferencesGroup>
        <ComboRow title="Nameservers">
          <TagInput label="Nameservers" values={nameservers} onChange={(v) => { setNameservers(v); markDirty() }} placeholder="8.8.8.8" mono validate={checkIP} />
        </ComboRow>
        <ComboRow title="Search Domains">
          <TagInput label="Search Domains" values={search} onChange={(v) => { setSearch(v); markDirty() }} placeholder="example.com" mono />
        </ComboRow>
      </PreferencesGroup>
    </div>
  )
}
