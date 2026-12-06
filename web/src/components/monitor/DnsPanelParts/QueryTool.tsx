import {
  dnsQuery,
  type DnsQueryResult
} from '@/lib/dnsApi'
import { Button, EmptyState, EntryRow, PreferencesGroup, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { useState } from 'react'
import { toast } from 'sonner'

export function QueryTool() {
  const [name, setName] = useState('')
  const [type, setType] = useState('A')
  const [result, setResult] = useState<DnsQueryResult | null>(null)
  const [busy, setBusy] = useState(false)

  const run = async () => {
    if (!name.trim()) return
    setBusy(true)
    try {
      setResult(await dnsQuery(name.trim(), type.trim()))
    } catch (err) {
      toast.error((err as Error).message)
      setResult(null)
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="space-y-3">
      <PreferencesGroup
        title="Resolve a Name"
        header={<Button variant="suggested" onClick={() => void run()} busy={busy}>Query</Button>}
      >
        <EntryRow
          title="Name"
          className="font-mono"
          placeholder="nas.home.arpa"
          value={name}
          onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => { if (e.key === 'Enter') void run() }}
        />
        <EntryRow title="Type" className="font-mono" value={type} onChange={(e) => setType(e.target.value)} />
      </PreferencesGroup>

      {result && (
        <TableGroup description={`rcode ${result.rcode}${result.query_ms > 0 ? ` · ${result.query_ms} ms` : ''}${result.server ? ` · ${result.server}` : ''}`}>
          {(result.answers ?? []).length === 0 ? (
            <EmptyState title="No Answer Records" />
          ) : (
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Name</TableHead>
                  <TableHead priority={2}>TTL</TableHead>
                  <TableHead>Type</TableHead>
                  <TableHead>Data</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(result.answers ?? []).map((a, i) => (
                  <TableRow key={i}>
                    <TableCell data-title className="font-mono text-xs">{a.name}</TableCell>
                    <TableCell className="text-muted-foreground">{a.ttl}</TableCell>
                    <TableCell className="font-mono text-xs">{a.type}</TableCell>
                    <TableCell className="font-mono text-xs break-all">{a.data}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )}
        </TableGroup>
      )}
    </div>
  )
}
