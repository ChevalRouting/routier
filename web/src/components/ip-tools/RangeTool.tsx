import type { IpcalcRangeCIDRs } from '@/api'
import { errorMessage, ErrorNote, ToolInput, useDebounced } from '@/components/ip-tools/shared'
import { api } from '@/lib/client'
import { Badge, CopyButton, PreferencesGroup, Row } from 'cheval-ui'
import { useEffect, useState } from 'react'

export function RangeTool() {
  const [start, setStart] = useState('192.0.2.5')
  const [end, setEnd] = useState('192.0.2.20')
  const qStart = useDebounced(start.trim())
  const qEnd = useDebounced(end.trim())
  const [result, setResult] = useState<IpcalcRangeCIDRs | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!qStart || !qEnd) {
      setResult(null)
      setError(null)
      return
    }
    let live = true
    api.apiToolsRangeGet({ start: qStart, end: qEnd })
      .then((res) => { if (live) { setResult(res as IpcalcRangeCIDRs); setError(null) } })
      .catch((err) => { if (live) { setResult(null); setError(errorMessage(err)) } })
    return () => { live = false }
  }, [qStart, qEnd])

  return (
    <div className="space-y-4">
      <PreferencesGroup>
        <ToolInput label="Start" value={start} onChange={(e) => setStart(e.target.value)} placeholder="192.0.2.5" />
        <ToolInput label="End" value={end} onChange={(e) => setEnd(e.target.value)} placeholder="192.0.2.20" />
      </PreferencesGroup>
      {error && <ErrorNote message={error} />}
      {result && (
        <PreferencesGroup title={`${result.cidrs.length} block${result.cidrs.length !== 1 ? 's' : ''}`} header={<CopyButton text={result.cidrs.join('\n')} />}>
          <Row>
            <div className="flex flex-wrap gap-1.5">
              {result.cidrs.map((c) => (
                <Badge key={c} variant="outline" className="font-mono">{c}</Badge>
              ))}
            </div>
          </Row>
        </PreferencesGroup>
      )}
    </div>
  )
}
