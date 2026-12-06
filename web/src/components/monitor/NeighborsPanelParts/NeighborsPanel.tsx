import type { TypesLLDPNeighbor as LLDPNeighbor, TypesNeighbor as Neighbor } from '@/api'
import { LLDPTable, NeighborTable } from '@/components/monitor/NeighborsPanel'
import { api } from '@/lib/client'
import { OnActionChange } from '@/components/monitor/shared'
import { NoticeBanner, ReloadButton, SearchInput, Spinner } from 'cheval-ui'
import { useCallback, useEffect, useMemo, useState } from 'react'

type NeighborsPanelShape = { onActionChange: OnActionChange }

export function NeighborsPanel({ onActionChange }: NeighborsPanelShape) {
  const [neighbors, setNeighbors] = useState<Neighbor[] | null>(null)
  const [lldp, setLldp] = useState<LLDPNeighbor[] | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [query, setQuery] = useState('')
  const [debouncedQuery, setDebouncedQuery] = useState('')

  useEffect(() => { const id = setTimeout(() => setDebouncedQuery(query), 300); return () => clearTimeout(id) }, [query])

  const refresh = useCallback(async () => {
    try {
      const [result, lldpResult] = await Promise.all([
        api.apiRoutingNeighborsGet({ q: debouncedQuery || undefined }),
        api.apiRoutingLldpGet({ q: debouncedQuery || undefined }),
      ])
      setNeighbors(result.neighbors ?? []); setLldp(lldpResult.neighbors ?? []); setError(null)
    } catch (e) { setError((e as Error).message) }
    finally { setLoading(false) }
  }, [debouncedQuery])

  useEffect(() => { refresh(); const id = setInterval(refresh, 10000); return () => clearInterval(id) }, [refresh])

  const split = useMemo(() => {
    if (!neighbors) return { v4: [], v6: [] }
    return { v4: neighbors.filter((n) => n.family === 'ipv4'), v6: neighbors.filter((n) => n.family === 'ipv6') }
  }, [neighbors])

  useEffect(() => {
    onActionChange(
      <div className="flex items-center gap-2">
        <SearchInput placeholder="Filter by IP, MAC, interface, state…" aria-label="Filter neighbors" value={query} onChange={(e) => setQuery(e.target.value)} onClear={() => setQuery('')} className="w-48 sm:w-64" />
        <ReloadButton onClick={refresh} loading={loading} />
      </div>
    )
  }, [query, loading, refresh, onActionChange])

  return (
    <div className="space-y-4">
      {error && <NoticeBanner intent="danger">{error}</NoticeBanner>}

      {loading && !neighbors ? <Spinner /> : (
        <div className="space-y-6">
          <NeighborTable label={`IPv4 - ARP (${split.v4.length})`} rows={split.v4} />
          <NeighborTable label={`IPv6 - NDP (${split.v6.length})`} rows={split.v6} />
          <LLDPTable label={`LLDP / CDP (${(lldp ?? []).length})`} rows={lldp ?? []} />
        </div>
      )}
    </div>
  )
}
