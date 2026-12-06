import type { TypesProcessInfo as ProcessInfo } from '@/api'
import { api } from '@/lib/client'
import { plural } from '@/lib/utils'
import { Button, cn, fmtBytes, Pagination, ReloadButton, SearchInput, type SortDirection, Spinner, StatusChip, Table, TableBody, TableCell, TableHead, TableHeader, TableRow, usePagination } from 'cheval-ui'
import { Pause, Play } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { OnActionChange } from './shared'

type ProcessesPanelShape = { onActionChange: OnActionChange }

export function procStateLabel(s: string): string {
  const m: Record<string, string> = { R: 'Running', S: 'Sleeping', D: 'Waiting', Z: 'Zombie', T: 'Stopped', I: 'Idle' }
  return m[s] ?? s
}


export function ProcessesPanel({ onActionChange }: ProcessesPanelShape) {
  const [procs, setProcs] = useState<ProcessInfo[] | null>(null)
  const [paused, setPaused] = useState(false)
  const [q, setQ] = useState('')
  const [sortField, setSortField] = useState<'cpu_pct' | 'mem_rss'>('cpu_pct')
  const [sortDir, setSortDir] = useState<'asc' | 'desc'>('desc')

  const fetchProcs = useCallback(async () => {
    try {
      const data = await api.apiStatsProcessesGet()
      setProcs(data.processes ?? [])
    } catch {}
  }, [])

  useEffect(() => { fetchProcs() }, [fetchProcs])
  useEffect(() => {
    if (paused) return
    const id = setInterval(fetchProcs, 5000)
    return () => clearInterval(id)
  }, [paused, fetchProcs])

  useEffect(() => {
    onActionChange(
      <div className="flex items-center gap-2">
        <SearchInput placeholder="Filter processes…" aria-label="Filter processes" value={q} onChange={(e) => setQ(e.target.value)} onClear={() => setQ('')} className="w-40 sm:w-56" />
        <Button variant="outline" onClick={() => setPaused((p) => !p)} className="gap-1.5">
          {paused ? <Play className="h-3.5 w-3.5" /> : <Pause className="h-3.5 w-3.5" />}
          {paused ? 'Resume' : 'Pause'}
        </Button>
        <ReloadButton onClick={fetchProcs} />
      </div>
    )
  }, [paused, q, fetchProcs, onActionChange])

  const sorted = useMemo(() => {
    if (!procs) return null
    let list = procs
    if (q) {
      const lq = q.toLowerCase()
      list = list.filter((p) => p.name.toLowerCase().includes(lq) || (p.cmd ?? '').toLowerCase().includes(lq))
    }
    return [...list].sort((a, b) => {
      const diff = a[sortField] - b[sortField]
      return sortDir === 'desc' ? -diff : diff
    })
  }, [procs, q, sortField, sortDir])

  const { page, setPage, totalPages, pageItems, total, pageSize } = usePagination(sorted ?? [], 25)

  const toggleSort = (field: 'cpu_pct' | 'mem_rss') => {
    if (sortField === field) setSortDir((d) => (d === 'desc' ? 'asc' : 'desc'))
    else { setSortField(field); setSortDir('desc') }
  }

  const sortOf = (field: 'cpu_pct' | 'mem_rss'): SortDirection => sortField !== field ? 'none' : sortDir === 'desc' ? 'descending' : 'ascending'

  return (
    <div className="space-y-3">
      {sorted && <p className="px-1 text-xs text-muted-foreground">{plural(sorted.length, 'Process', 'Processes')}</p>}
      {!sorted ? <Spinner /> : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-16" priority={3}>PID</TableHead>
              <TableHead>Name</TableHead>
              <TableHead priority={2}>Command</TableHead>
              <TableHead className="w-24 text-right" sort={sortOf('cpu_pct')} onSort={() => toggleSort('cpu_pct')}>CPU %</TableHead>
              <TableHead className="w-28 text-right" sort={sortOf('mem_rss')} onSort={() => toggleSort('mem_rss')}>Memory</TableHead>
              <TableHead priority={2}>State</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {pageItems.map((p) => (
              <TableRow key={p.pid}>
                <TableCell className="font-mono text-xs text-muted-foreground">{p.pid}</TableCell>
                <TableCell data-title className="font-mono font-medium">{p.name}</TableCell>
                <TableCell data-wide className="font-mono text-xs text-muted-foreground max-w-xs truncate">{p.cmd || '–'}</TableCell>
                <TableCell className={cn(
                  'text-right font-mono tabular-nums text-xs',
                  p.cpu_pct > 50 ? 'text-danger' : p.cpu_pct > 20 ? 'text-warning' : '',
                )}>
                  {p.cpu_pct.toFixed(1)}%
                </TableCell>
                <TableCell className="text-right font-mono tabular-nums text-xs">{fmtBytes(p.mem_rss)}</TableCell>
                <TableCell>
                  <StatusChip intent={p.state === 'R' ? 'success' : p.state === 'Z' ? 'danger' : 'neutral'} label={procStateLabel(p.state)} />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {sorted && totalPages > 1 && (
        <Pagination page={page} totalPages={totalPages} total={total} pageSize={pageSize} onPage={setPage} unit="processes" />
      )}
    </div>
  )
}
