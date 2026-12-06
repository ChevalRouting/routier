import type {
  TypesHAStatusResponse as HAStatusResponse,
  TypesNeighborStat as NeighborStat,
  TypesStatsResponse as StatsResponse,
  TypesSystemHistoryPoint as SystemHistoryPoint,
} from '@/api'
import { api } from '@/lib/client'
import { Button, Card, fmtBytes, fmtUptime, ReloadButton, Spinner, StateChip, StatStrip, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { TimeSeriesChart } from 'cheval-ui/charts'
import { Cpu, MemoryStick, Pause, Play } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { InterfaceDetails } from './InterfaceDetails'
import { Legend, OnActionChange, VRRPState } from './shared'
import { SERIES } from '@/lib/palette'

type SystemPanelShape = { onActionChange: OnActionChange }

type RatesShape = { rx: number; tx: number }

export function SystemPanel({ onActionChange }: SystemPanelShape) {
  const [selectedInterface, setSelectedInterface] = useState<string | null>(null)
  const [stats, setStats] = useState<StatsResponse | null>(null)
  const [prev, setPrev] = useState<StatsResponse | null>(null)
  const [paused, setPaused] = useState(false)
  const [haStatus, setHAStatus] = useState<HAStatusResponse | null>(null)
  const [sysHistory, setSysHistory] = useState<SystemHistoryPoint[]>([])
  const [neighborStats, setNeighborStats] = useState<NeighborStat[]>([])

  const fetchStats = useCallback(async () => {
    try {
      const data = await api.apiStatsGet()
      setStats((current) => {
        setPrev(current)
        return data
      })
    } catch {}
  }, [])

  useEffect(() => { fetchStats() }, [fetchStats])
  useEffect(() => {
    if (paused) return
    const id = setInterval(fetchStats, 2000)
    return () => clearInterval(id)
  }, [paused, fetchStats])
  useEffect(() => {
    const run = async () => { try { setHAStatus(await api.apiHaStatusGet()) } catch {} }
    run(); const id = setInterval(run, 5000); return () => clearInterval(id)
  }, [])
  useEffect(() => {
    const load = () => api.apiStatsHistoryGet({ minutes: 60, series: 'system' }).then((d) => setSysHistory(d.system ?? [])).catch(() => {})
    load(); const id = setInterval(load, 60_000); return () => clearInterval(id)
  }, [])
  useEffect(() => {
    const load = () => api.apiStatsNeighborsGet().then((d) => { setNeighborStats(d.neighbors ?? []) }).catch(() => {})
    load(); const id = setInterval(load, 60_000); return () => clearInterval(id)
  }, [])
  useEffect(() => {
    onActionChange(
      <div className="flex items-center gap-2">
        <Button variant="outline" onClick={() => setPaused((p) => !p)} className="gap-1.5">
          {paused ? <Play className="h-3.5 w-3.5" /> : <Pause className="h-3.5 w-3.5" />}
          {paused ? 'Resume' : 'Pause'}
        </Button>
        <ReloadButton onClick={fetchStats} />
      </div>
    )
  }, [paused, fetchStats, onActionChange])

  const vrrpByIface = useMemo<Record<string, VRRPState>>(() => {
    const map: Record<string, VRRPState> = {}
    for (const inst of haStatus?.vrrp ?? []) {
      const prev = map[inst.interface]
      if (!prev || prev === 'UNKNOWN' || (prev !== 'MASTER' && inst.state === 'MASTER'))
        map[inst.interface] = inst.state as VRRPState
    }
    return map
  }, [haStatus])

  const rates: Record<string, RatesShape> = {}
  if (prev && stats) {
    for (const iface of Object.keys(stats.interfaces ?? {})) {
      const cur = stats.interfaces![iface]
      const prv = prev.interfaces?.[iface]
      if (prv) rates[iface] = { rx: Math.max(0, cur.rx_bytes - prv.rx_bytes) / 2, tx: Math.max(0, cur.tx_bytes - prv.tx_bytes) / 2 }
    }
  }

  const usageData = useMemo(() => sysHistory.map((p) => ({ ts: p.ts, cpu: p.cpu_pct, mem: p.mem_total > 0 ? (p.mem_used / p.mem_total) * 100 : 0 })), [sysHistory])

  const v4Reachable = neighborStats.filter((n) => n.family === 'ipv4' && n.state === 'REACHABLE').length
  const v4Total     = neighborStats.filter((n) => n.family === 'ipv4').length
  const v6Reachable = neighborStats.filter((n) => n.family === 'ipv6' && n.state === 'REACHABLE').length
  const v6Total     = neighborStats.filter((n) => n.family === 'ipv6').length

  const sys = stats?.system

  return (
    <div className="space-y-6">
      {selectedInterface && <InterfaceDetails name={selectedInterface} onClose={() => setSelectedInterface(null)} />}
      {!sys ? <Spinner /> : (
        <>
          <StatStrip
            items={[
              {
                key: 'cpu',
                icon: Cpu,
                label: 'CPU',
                value: `${sys.cpu_percent.toFixed(1)}%`,
                caption: `load ${sys.load1.toFixed(2)} / ${sys.load5.toFixed(2)} / ${sys.load15.toFixed(2)} · ${sys.processes} proc · up ${fmtUptime(sys.uptime_seconds)}`,
                percent: sys.cpu_percent,
                warn: sys.cpu_percent > 70,
              },
              {
                key: 'memory',
                icon: MemoryStick,
                label: 'Memory',
                value: fmtBytes(sys.mem_used),
                caption: `of ${fmtBytes(sys.mem_total)}${sys.swap_total > 0 ? ` · swap ${fmtBytes(sys.swap_used)}/${fmtBytes(sys.swap_total)}` : ''} · buf ${fmtBytes(sys.mem_buffers)}`,
                percent: sys.mem_total > 0 ? (sys.mem_used / sys.mem_total) * 100 : undefined,
              },
              { key: 'ipv4', label: 'IPv4 Neighbors', value: v4Total, caption: v4Total > 0 ? `${v4Reachable} reachable` : 'No data' },
              { key: 'ipv6', label: 'IPv6 Neighbors', value: v6Total, caption: v6Total > 0 ? `${v6Reachable} reachable` : 'No data' },
            ]}
          />

          {usageData.length > 0 && (
            <TableGroup title="Last Hour" header={<Legend items={[{ color: SERIES.cpu, label: 'CPU' }, { color: SERIES.mem, label: 'Memory' }]} />}>
              <Card className="p-4">
                <TimeSeriesChart data={usageData} series={[{ dataKey: 'cpu', label: 'CPU %', color: SERIES.cpu }, { dataKey: 'mem', label: 'Mem %', color: SERIES.mem }]} yFormatter={(v) => `${Math.round(v)}%`} height={160} />
              </Card>
            </TableGroup>
          )}

          <TableGroup title="Network Interfaces">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Interface</TableHead>
                  <TableHead>State</TableHead>
                  <TableHead className="text-right">RX Rate</TableHead>
                  <TableHead className="text-right">TX Rate</TableHead>
                  <TableHead className="text-right" priority={3}>RX Total</TableHead>
                  <TableHead className="text-right" priority={3}>TX Total</TableHead>
                  <TableHead className="text-right" priority={2}>Errors</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {Object.entries(stats.interfaces ?? {}).sort(([a], [b]) => a.localeCompare(b)).map(([name, iface]) => (
                  <TableRow key={name} openLabel={name} onClick={() => setSelectedInterface(name)}>
                    <TableCell data-title className="font-mono font-medium">{name}</TableCell>
                    <TableCell>
                      {vrrpByIface[name] ? (
                        <StateChip state={vrrpByIface[name]} />
                      ) : (
                        <StateChip state={iface.operstate} />
                      )}
                    </TableCell>
                    <TableCell className="text-right font-mono text-xs tabular-nums">{rates[name] ? fmtBytes(rates[name].rx) + '/s' : '-'}</TableCell>
                    <TableCell className="text-right font-mono text-xs tabular-nums">{rates[name] ? fmtBytes(rates[name].tx) + '/s' : '-'}</TableCell>
                    <TableCell className="text-right font-mono text-xs text-muted-foreground">{fmtBytes(iface.rx_bytes)}</TableCell>
                    <TableCell className="text-right font-mono text-xs text-muted-foreground">{fmtBytes(iface.tx_bytes)}</TableCell>
                    <TableCell className="text-right font-mono text-xs">
                      {iface.rx_errors + iface.tx_errors > 0
                        ? <span className="text-danger">{iface.rx_errors + iface.tx_errors}</span>
                        : <span className="text-muted-foreground">0</span>}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </TableGroup>
        </>
      )}
    </div>
  )
}
