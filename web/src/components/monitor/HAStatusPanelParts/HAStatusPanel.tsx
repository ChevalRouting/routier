import type { TypesHAStatusResponse as HAStatusResponse, TypesVRRPInstanceStatus as VRRPInstanceStatus } from '@/api'
import { VRRPInstanceDialog, vrrpInstanceKey } from '@/components/monitor/HAStatusPanel'
import { OnActionChange } from '@/components/monitor/shared'
import { api } from '@/lib/client'
import { Badge, BreakdownRow, EmptyState, NoticeBanner, PreferencesGroup, ReloadButton, Row, Spinner, StateChip, StatusChip, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { useCallback, useEffect, useState } from 'react'

type HAStatusPanelShape = { onActionChange: OnActionChange }

type BreakdownShape = { title: string; counts: Record<string, number>; total: number; upper?: boolean }

function Breakdown({ title, counts, total, upper }: BreakdownShape) {
  const entries = Object.entries(counts).sort((a, b) => b[1] - a[1])
  if (entries.length === 0) return null
  return (
    <PreferencesGroup title={title}>
      <div className="space-y-2 px-4 py-3">
        {entries.map(([key, count]) => <BreakdownRow key={key} label={upper ? key.toUpperCase() : key} count={count} total={total} colorClass="bg-tint" />)}
      </div>
    </PreferencesGroup>
  )
}

export function HAStatusPanel({ onActionChange }: HAStatusPanelShape) {
  const [data, setData] = useState<HAStatusResponse | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [selected, setSelected] = useState<VRRPInstanceStatus | null>(null)

  const refresh = useCallback(async () => {
    try { const result = await api.apiHaStatusGet(); setData(result); setError(null) }
    catch (e) { setError((e as Error).message) }
    finally { setLoading(false) }
  }, [])

  useEffect(() => { refresh(); const id = setInterval(refresh, 5000); return () => clearInterval(id) }, [refresh])

  useEffect(() => {
    onActionChange(<ReloadButton onClick={refresh} loading={loading} />)
    return () => onActionChange(null)
  }, [loading, refresh, onActionChange])

  const vrrp = data?.vrrp ?? []
  const conntrackd = data?.conntrackd

  return (
    <div className="space-y-6">
      {error && <NoticeBanner intent="danger">{error}</NoticeBanner>}

      {loading && !data ? <Spinner /> : data ? (
        <>
          <TableGroup title="VRRP Instances">
            {vrrp.length === 0
              ? <EmptyState title="No VRRP Instances" />
              : (
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>Instance</TableHead>
                      <TableHead>Interface</TableHead>
                      <TableHead priority={3}>VRID</TableHead>
                      <TableHead priority={3}>Priority</TableHead>
                      <TableHead>State</TableHead>
                      <TableHead priority={2}>Virtual IPs</TableHead>
                      <TableHead priority={2}>Master</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {vrrp.map((inst) => (
                      <TableRow key={`${inst.interface}-${inst.id}`} openLabel={inst.name || vrrpInstanceKey(inst)} onClick={() => setSelected(inst)}>
                        <TableCell data-title>
                          <div className="font-medium">{inst.name || <span className="font-mono">{vrrpInstanceKey(inst)}</span>}</div>
                          {inst.name && <div className="font-mono text-xs text-muted-foreground">{vrrpInstanceKey(inst)}</div>}
                        </TableCell>
                        <TableCell className="font-mono text-xs">{inst.interface}</TableCell>
                        <TableCell className="tabular-nums">{inst.id}</TableCell>
                        <TableCell className="tabular-nums">{inst.priority || '-'}</TableCell>
                        <TableCell><StateChip state={inst.state} /></TableCell>
                        <TableCell>
                          <div className="flex flex-wrap gap-1.5">
                            {(inst.vips ?? []).map((vip) => <Badge key={vip} variant="neutral" className="font-mono">{vip}</Badge>)}
                          </div>
                        </TableCell>
                        <TableCell className="font-mono text-xs text-muted-foreground">{inst.master_ip && inst.master_ip !== 'this system' ? inst.master_ip : '-'}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
          </TableGroup>

          <PreferencesGroup title="Connection Tracking (conntrackd)">
            {conntrackd ? (
              <>
                <Row title="Status"><StatusChip intent={conntrackd.running ? 'success' : 'neutral'} label={conntrackd.running ? 'Running' : 'Stopped'} /></Row>
                {conntrackd.running && <Row title="Tracked Connections"><span className="font-mono tabular-nums">{conntrackd.entries.toLocaleString()}</span></Row>}
              </>
            ) : <Row title="Not configured" />}
          </PreferencesGroup>

          {conntrackd && (
            <>
              <Breakdown title="By Protocol" counts={conntrackd.by_proto ?? {}} total={conntrackd.entries} upper />
              <Breakdown title="TCP States" counts={conntrackd.tcp_states ?? {}} total={Object.values(conntrackd.tcp_states ?? {}).reduce((s, n) => s + n, 0)} />
            </>
          )}
        </>
      ) : null}

      <VRRPInstanceDialog inst={selected} onClose={() => setSelected(null)} />
    </div>
  )
}
