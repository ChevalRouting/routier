import type { IpcalcReverseDNS } from '@/api'
import { errorMessage, ErrorNote, ToolInput, useDebounced } from '@/components/ip-tools/shared'
import { api } from '@/lib/client'
import { CopyButton, PreferencesGroup, Row } from 'cheval-ui'
import { useEffect, useState } from 'react'

export function ReverseTool() {
  const [input, setInput] = useState('198.51.100.192')
  const query = useDebounced(input.trim())
  const [result, setResult] = useState<IpcalcReverseDNS | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (!query) {
      setResult(null)
      setError(null)
      return
    }
    let live = true
    api.apiToolsReverseGet({ ip: query })
      .then((res) => { if (live) { setResult(res as IpcalcReverseDNS); setError(null) } })
      .catch((err) => { if (live) { setResult(null); setError(errorMessage(err)) } })
    return () => { live = false }
  }, [query])

  return (
    <div className="space-y-4">
      <PreferencesGroup>
        <ToolInput
          label="Address or CIDR"
          hint="A CIDR aligned to an octet (IPv4) or nibble (IPv6) boundary also shows its delegation zone."
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder="198.51.100.192 or 2001:db8::/32"
        />
      </PreferencesGroup>
      {error && <ErrorNote message={error} />}
      {result && (
        <PreferencesGroup>
          <Row title="PTR Name">
            <span className="break-all font-mono text-sm">{result.name}</span>
            <CopyButton text={result.name} />
          </Row>
          {result.zone && (
            <Row title="Delegation Zone">
              <span className="break-all font-mono text-sm">{result.zone}</span>
              <CopyButton text={result.zone} />
            </Row>
          )}
        </PreferencesGroup>
      )}
    </div>
  )
}
