import { readEventStream } from '@/lib/eventStream'
import { Badge, Button, DetailRow, DetailSection, EmptyState, SearchInput, Sheet, StatusChip, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { Pause, Play, Trash2 } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'

type RowShape = { id: number }

interface DnsQuery {
  time: string
  client: string
  port: string
  name: string
  class: string
  type: string
  flags: string
  dest?: string
  raw: string
}

type Row = DnsQuery & RowShape

const FLAG_MEANINGS: Record<string, string> = {
  '+': 'recursion desired',
  '-': 'recursion not desired',
  E: 'EDNS',
  T: 'over TCP',
  D: 'DNSSEC OK',
  C: 'checking disabled',
  S: 'signed (TSIG/SIG0)',
  V: 'valid cookie',
  K: 'DNS cookie',
}

function decodeFlags(flags: string): string[] {
  const out: string[] = []
  for (const ch of flags) {
    if (FLAG_MEANINGS[ch] && !out.includes(FLAG_MEANINGS[ch])) out.push(FLAG_MEANINGS[ch])
  }
  return out
}

function shortTime(time: string): string {
  const parts = time.split(' ')
  return parts.length > 1 ? parts[1] : time
}

let counter = 0

function parseQuery(data: string): DnsQuery | null {
  try {
    return JSON.parse(data) as DnsQuery
  } catch {
    return null
  }
}

export function DnsQueriesPanel() {
  const [rows, setRows] = useState<Row[]>([])
  const [live, setLive] = useState(true)
  const [status, setStatus] = useState('Connecting…')
  const [q, setQ] = useState('')
  const [selected, setSelected] = useState<Row | null>(null)
  const connectedRef = useRef(false)
  const abortRef = useRef<AbortController | null>(null)

  useEffect(() => {
    if (!live) {
      abortRef.current?.abort()
      abortRef.current = null
      return
    }

    const controller = new AbortController()
    abortRef.current = controller

    let retry: ReturnType<typeof setTimeout>
    const addQuery = (data: string) => {
      const parsed = parseQuery(data)
      if (parsed) setRows((prev) => [{ ...parsed, id: counter++ }, ...prev].slice(0, 500))
    }

    const markLive = () => {
      connectedRef.current = true
      setStatus('Live')
    }

    const run = async () => {
      setStatus('Connecting…')
      const history = connectedRef.current ? '?history=0' : ''
      try {
        await readEventStream(`/api/dns/queries/stream${history}`, controller.signal, addQuery, markLive)
        throw new Error('Query stream disconnected')
      } catch (err) {
        if (!controller.signal.aborted) {
          setStatus(`${err instanceof Error ? err.message : 'Connection failed'}, retrying…`)
          retry = setTimeout(run, 3000)
        }
      }
    }

    run()
    return () => { controller.abort(); clearTimeout(retry) }
  }, [live])

  const filtered = useMemo(() => {
    if (!q) return rows
    const lq = q.toLowerCase()
    return rows.filter((r) =>
      r.name.toLowerCase().includes(lq) || r.client.includes(lq) || r.type.toLowerCase().includes(lq),
    )
  }, [rows, q])

  const streaming = live && status === 'Live'

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <SearchInput
          placeholder="Filter by name, client or type…"
          aria-label="Filter queries"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          onClear={() => setQ('')}
          className="max-w-xs"
        />
        <span role="status"><StatusChip intent={streaming ? 'success' : 'neutral'} label={live ? status : 'Paused'} pulse={streaming} /></span>
        <span className="text-xs text-muted-foreground">{filtered.length} queries</span>
        <div className="ml-auto flex items-center gap-2">
          <Button variant="outline" onClick={() => setLive((v) => !v)} className="gap-1.5">
            {live ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
            {live ? 'Pause' : 'Resume'}
          </Button>
          <Button variant="ghost" size="icon" onClick={() => setRows([])} aria-label="Clear" title="Clear">
            <Trash2 className="h-4 w-4" />
          </Button>
        </div>
      </div>

      {filtered.length === 0 ? (
        <EmptyState title={q && rows.length > 0 ? 'No Results' : live ? 'Waiting for Queries' : 'Paused'} />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-28">Time</TableHead>
              <TableHead>Client</TableHead>
              <TableHead>Name</TableHead>
              <TableHead className="w-20">Type</TableHead>
              <TableHead className="w-16" priority={3}>Class</TableHead>
              <TableHead className="w-24" priority={2}>Flags</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {filtered.map((r) => (
              <TableRow key={r.id} openLabel={r.name} onClick={() => setSelected(r)}>
                <TableCell className="font-mono text-xs text-muted-foreground tabular-nums">{shortTime(r.time)}</TableCell>
                <TableCell className="font-mono text-xs">{r.client}</TableCell>
                <TableCell data-title className="font-mono truncate max-w-xs">{r.name}</TableCell>
                <TableCell><Badge variant="info" className="font-mono">{r.type}</Badge></TableCell>
                <TableCell className="font-mono text-xs text-muted-foreground">{r.class}</TableCell>
                <TableCell className="font-mono text-xs text-muted-foreground">{r.flags}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      <Sheet open={selected !== null} onClose={() => setSelected(null)} title={selected?.name ?? 'Query'} inspector dirty={false}>
        {selected && (
          <DetailSection>
            <DetailRow label="Timestamp" mono>{selected.time || '–'}</DetailRow>
            <DetailRow label="Client" mono>{selected.client}#{selected.port}</DetailRow>
            <DetailRow label="Query" mono>{selected.name} {selected.class} {selected.type}</DetailRow>
            {selected.dest && <DetailRow label="Resolver" mono>{selected.dest}</DetailRow>}
            <DetailRow label="Flags" mono>
              {selected.flags}{decodeFlags(selected.flags).length > 0 && <span className="text-muted-foreground"> ({decodeFlags(selected.flags).join(', ')})</span>}
            </DetailRow>
            <DetailRow label="Raw" mono><span className="break-all">{selected.raw}</span></DetailRow>
          </DetailSection>
        )}
      </Sheet>
    </div>
  )
}
