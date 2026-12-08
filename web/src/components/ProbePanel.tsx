import { api, apiRequest } from '@/lib/client'
import { DetailHeader, DetailRow, DetailSection, EmptyState, Sheet, StatusChip, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { TimeSeriesChart } from 'cheval-ui/charts'
import { useEffect, useState } from 'react'
import { SERIES } from '@/lib/palette'

type ProbesShape2 = { probes?: Record<string, ProbePoint[]> }

type ProbesShape = { probes?: Record<string, ProbePoint[]> }

type ProbeStatusShape = { point?: ProbePoint }

type ProbeDetailShape = { probe: PingProbe; points: ProbePoint[]; current?: ProbePoint }

interface PingProbe { name: string; target: string; interval?: number; timeout?: number }
interface Monitoring { collection?: Record<string, number>; probes?: PingProbe[] }
interface ProbePoint { ts: number; name: string; target: string; reachable: boolean; rtt_avg_ms?: number }

function ProbeStatus({ point }: ProbeStatusShape) {
  if (!point) return null
  return <StatusChip intent={point.reachable ? 'success' : 'danger'} label={point.reachable && point.rtt_avg_ms != null ? `${point.rtt_avg_ms.toFixed(1)} ms` : 'Down'} />
}

function ProbeDetail({ probe, points, current }: ProbeDetailShape) {
  return (
    <>
      <DetailHeader subtitle={<span className="font-mono">{probe.target}</span>} status={<ProbeStatus point={current} />} />
      <DetailSection>
        <DetailRow label="Interval">{probe.interval ?? 300} s</DetailRow>
        <DetailRow label="Timeout">{probe.timeout ?? 5000} ms</DetailRow>
        {current && <DetailRow label="Last Sample">{new Date(current.ts * 1000).toLocaleString()}</DetailRow>}
      </DetailSection>
      <DetailSection title="Last 24 Hours">
        {points.length === 0
          ? <p className="py-3 text-sm text-muted-foreground">No samples collected yet</p>
          : <div className="py-3"><TimeSeriesChart data={points.map((point) => ({ ts: point.ts, rtt: point.rtt_avg_ms ?? null }))} series={[{ dataKey: 'rtt', label: 'Average RTT (ms)', color: SERIES.rtt }]} yFormatter={(value) => `${Number(value).toFixed(1)} ms`} height={160} /></div>}
      </DetailSection>
    </>
  )
}

export function ProbePanel() {
  const [monitoring, setMonitoring] = useState<Monitoring>({ probes: [] })
  const [history, setHistory] = useState<Record<string, ProbePoint[]>>({})
  const [latest, setLatest] = useState<Record<string, ProbePoint>>({})
  const [openIndex, setOpenIndex] = useState<number | null>(null)

  const loadHistory = () => Promise.all([
    api.apiStatsHistoryGet({ minutes: 1440, series: 'probes' }),
    api.apiStatsHistoryGet({ minutes: 60, series: 'probes' }),
  ]).then(([day, hour]) => {
    setHistory((day as unknown as ProbesShape2).probes ?? {})
    const recent = (hour as unknown as ProbesShape).probes ?? {}
    setLatest(Object.fromEntries(Object.entries(recent).flatMap(([name, points]) => points.length ? [[name, points[points.length - 1]]] : [])))
  }).catch(() => { setHistory({}); setLatest({}) })

  useEffect(() => {
    apiRequest<Monitoring | null>('/api/config/monitoring').then((value) => setMonitoring(value ?? { probes: [] })).catch(() => {})
    loadHistory()
    const timer = setInterval(loadHistory, 60_000)
    return () => clearInterval(timer)
  }, [])

  const probes = monitoring.probes ?? []
  const opened = openIndex === null ? undefined : probes[openIndex]

  return (
    <TableGroup title="Connectivity Probes">
      {probes.length === 0 ? (
        <EmptyState title="No Connectivity Probes" message="Add targets under Monitoring › Network › Probes" />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Probe</TableHead>
              <TableHead className="text-right">Status</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {probes.map((probe, index) => (
              <TableRow key={`${probe.name}-${index}`} openLabel={`${probe.name} probe`} onClick={() => setOpenIndex(index)}>
                <TableCell data-title>
                  <div>{probe.name}</div>
                  <div className="font-mono text-xs text-muted-foreground">{probe.target}</div>
                </TableCell>
                <TableCell className="text-right"><ProbeStatus point={latest[probe.name]} /></TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      <Sheet open={opened !== undefined} onClose={() => setOpenIndex(null)} title={opened?.name ?? 'Probe'} inspector dirty={false}>
        {opened && <ProbeDetail probe={opened} points={history[opened.name] ?? []} current={latest[opened.name]} />}
      </Sheet>
    </TableGroup>
  )
}
