import type { TypesStatsHistoryResponse as StatsHistoryResponse } from '@/api'
import { api } from '@/lib/client'
import { useIfaceLabels } from '@/lib/ifaceNames'
import { Card, fmtBitrate, fmtBytes, fmtPps, Select, SelectContent, SelectItem, SelectTrigger, SelectValue, Spinner, TableGroup } from 'cheval-ui'
import { TimeSeriesChart } from 'cheval-ui/charts'
import { useEffect, useMemo, useRef, useState } from 'react'
import { C, Legend, OnActionChange, PERIODS } from './shared'
import { WatchedFlows } from './WatchedFlows'

type TrafficPanelShape = { onActionChange: OnActionChange }

export function TrafficPanel({ onActionChange }: TrafficPanelShape) {
  const [history, setHistory] = useState<StatsHistoryResponse | null>(null)
  const [loading, setLoading] = useState(true)
  const [periodIdx, setPeriodIdx] = useState(0)
  const [selectedIface, setSelectedIface] = useState<string>('__all__')
  const selectedIfaceRef = useRef(selectedIface)
  useEffect(() => { selectedIfaceRef.current = selectedIface }, [selectedIface])
  const [ifaceNames, setIfaceNames] = useState<string[]>([])
  const ifaceLabel = useIfaceLabels()
  const period = PERIODS[periodIdx]

  useEffect(() => {
    setLoading(true)
    api.apiStatsHistoryGet({ minutes: period.minutes })
      .then((data) => {
        setHistory(data)
        const keys = Object.keys(data.interfaces ?? {}).sort()
        setIfaceNames(keys)
        setSelectedIface((prev) => (prev === '__all__' || keys.includes(prev) ? prev : '__all__'))
      })
      .catch(() => {}).finally(() => setLoading(false))
    const id = setInterval(() => {
      if (selectedIfaceRef.current === '__all__') api.apiStatsHistoryGet({ minutes: period.minutes }).then(setHistory).catch(() => {})
    }, 60_000)
    return () => clearInterval(id)
  }, [period.minutes])

  useEffect(() => {
    if (selectedIface === '__all__') return
    setLoading(true)
    api.apiStatsHistoryGet({ minutes: period.minutes, iface: selectedIface }).then(setHistory).catch(() => {}).finally(() => setLoading(false))
    const id = setInterval(() => { api.apiStatsHistoryGet({ minutes: period.minutes, iface: selectedIface }).then(setHistory).catch(() => {}) }, 60_000)
    return () => clearInterval(id)
  }, [selectedIface, period.minutes])

  const ifaceData = useMemo(() => {
    if (!history) return []
    const rows = selectedIface === '__all__' ? (history.total ?? []) : (history.interfaces?.[selectedIface] ?? [])
    return rows.map((p) => ({ ts: p.ts, rx_bytes_ps: p.rx_bytes_ps, tx_bytes_ps: p.tx_bytes_ps, rx_pps: p.rx_pps, tx_pps: p.tx_pps }))
  }, [history, selectedIface])

  const usageData = useMemo(() => {
    const points = []
    let rx = 0, tx = 0
    for (let i = 0; i < ifaceData.length; i++) {
      const p = ifaceData[i]
      if (i > 0) {
        const dt = p.ts - ifaceData[i - 1].ts
        rx += (p.rx_bytes_ps ?? 0) * dt
        tx += (p.tx_bytes_ps ?? 0) * dt
      }
      points.push({ ts: p.ts, rx_bytes: rx, tx_bytes: tx })
    }
    return points
  }, [ifaceData])

  const usageTotal = useMemo(() => {
    if (!history?.usage) return null
    return selectedIface === '__all__' ? history.usage.total : history.usage.per_iface?.[selectedIface]
  }, [history, selectedIface])

  const labelKey = ifaceNames.map(ifaceLabel).join('\n')

  useEffect(() => {
    const labels = labelKey.split('\n')
    onActionChange(
      <div className="flex items-center gap-2">
        {ifaceNames.length > 0 && (
          <Select value={selectedIface} onValueChange={setSelectedIface}>
            <SelectTrigger className="w-44" aria-label="Interface">
              <SelectValue placeholder="Select interface" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="__all__">All interfaces</SelectItem>
              {ifaceNames.map((name, i) => <SelectItem key={name} value={name} className="font-mono">{labels[i]}</SelectItem>)}
            </SelectContent>
          </Select>
        )}
        <Select value={String(periodIdx)} onValueChange={(v) => setPeriodIdx(Number(v))}>
          <SelectTrigger className="w-24" aria-label="Period">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {PERIODS.map((p, i) => <SelectItem key={p.label} value={String(i)}>{p.label}</SelectItem>)}
          </SelectContent>
        </Select>
      </div>
    )
  }, [ifaceNames, labelKey, selectedIface, periodIdx, onActionChange])

  if (loading) return <Spinner />

  const legend = [{ color: C.rx, label: 'RX' }, { color: C.tx, label: 'TX' }]

  return (
    <div className="space-y-6">
      <WatchedFlows />
      <TableGroup title="Data Consumption" header={<span className="text-xs text-muted-foreground tabular-nums">RX {fmtBytes(usageTotal?.rx_bytes ?? 0)} · TX {fmtBytes(usageTotal?.tx_bytes ?? 0)}</span>}>
        <Card className="p-4">
          <TimeSeriesChart data={usageData} series={[{ dataKey: 'rx_bytes', label: 'RX', color: C.rx }, { dataKey: 'tx_bytes', label: 'TX', color: C.tx }]} yFormatter={fmtBytes} height={200} />
        </Card>
      </TableGroup>
      <TableGroup title="Bandwidth" header={<Legend items={legend} />}>
        <Card className="p-4">
          <TimeSeriesChart data={ifaceData} series={[{ dataKey: 'rx_bytes_ps', label: 'RX', color: C.rx }, { dataKey: 'tx_bytes_ps', label: 'TX', color: C.tx }]} yFormatter={fmtBitrate} height={200} />
        </Card>
      </TableGroup>
      <TableGroup title="Packets per Second" header={<Legend items={legend} />}>
        <Card className="p-4">
          <TimeSeriesChart data={ifaceData} series={[{ dataKey: 'rx_pps', label: 'RX pkt/s', color: C.rx }, { dataKey: 'tx_pps', label: 'TX pkt/s', color: C.tx }]} yFormatter={fmtPps} height={200} />
        </Card>
      </TableGroup>
    </div>
  )
}

export type LogSource = 'messages' | 'dmesg'
export type LogSubTab = LogSource | 'settings'

