import type { TypesFlow as Flow, TypesFlowSankeyResponse as FlowSankeyResponse, TypesFlowSeriesResponse as FlowSeriesResponse, TypesFlowStatus as FlowStatus, TypesFlowTopEntry as FlowTopEntry } from '@/api'
import { FlowCollectors } from '@/components/monitor/FlowsPanelParts/FlowCollectors'
import { FlowRecentTable } from '@/components/monitor/FlowsPanelParts/FlowRecentTable'
import { FlowSankey, sankeyDimensions, SankeyViewSelect, type SankeyView } from '@/components/monitor/FlowsPanelParts/FlowSankey'
import { FlowDimensionSelect, FlowTopTable, type FlowDimension } from '@/components/monitor/FlowsPanelParts/FlowTopTable'
import { Legend, OnActionChange, PERIODS } from '@/components/monitor/shared'
import { api } from '@/lib/client'
import { useIfaceLabels } from '@/lib/ifaceNames'
import { SERIES_CYCLE } from '@/lib/palette'
import { Button, Card, EmptyState, fmtBitrate, NoticeBanner, ReloadButton, Select, SelectContent, SelectItem, SelectTrigger, SelectValue, Spinner, StatStrip, TableGroup } from 'cheval-ui'
import { TimeSeriesChart } from 'cheval-ui/charts'
import { ArrowDownUp, CircleAlert, Database, Gauge, Send } from 'lucide-react'
import { useCallback, useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router-dom'

const FLOW_PERIODS = PERIODS.filter((p) => p.minutes <= 10080)
const REFRESH_MS = 30_000

type FlowData = { status: FlowStatus; series: FlowSeriesResponse; sankey: FlowSankeyResponse; top: FlowTopEntry[]; flows: Flow[] }
type SeriesRow = Record<string, number | null>

type PivotedSeries = { rows: SeriesRow[]; ifaces: string[] }

function pivotSeries(series: FlowSeriesResponse): PivotedSeries {
  const ifaces = [...new Set(series.points.map((p) => p.iface))].sort()
  const byTs = new Map<number, SeriesRow>()
  for (const p of series.points) {
    const ts = Math.floor(p.ts / series.bucket) * series.bucket
    const row = byTs.get(ts) ?? { ts }
    row[p.iface || 'local'] = ((row[p.iface || 'local'] ?? 0) as number) + p.bytes / series.bucket
    byTs.set(ts, row)
  }

  return { rows: [...byTs.values()].sort((a, b) => (a.ts as number) - (b.ts as number)), ifaces: ifaces.map((i) => i || 'local') }
}

function datagramsSent(status: FlowStatus): string {
  return status.collectors.reduce((sum, c) => sum + c.sent, 0).toLocaleString()
}

type FlowsPanelShape = { onActionChange: OnActionChange }

export function FlowsPanel({ onActionChange }: FlowsPanelShape) {
  const [periodIdx, setPeriodIdx] = useState(2)
  const [dimension, setDimension] = useState<FlowDimension>('src')
  const [view, setView] = useState<SankeyView>('hosts')
  const [address, setAddress] = useState('')
  const [debouncedAddress, setDebouncedAddress] = useState('')
  const [data, setData] = useState<FlowData | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const ifaceLabel = useIfaceLabels()
  const minutes = FLOW_PERIODS[periodIdx].minutes

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      const [status, series, sankey, top, recent] = await Promise.all([
        api.apiFlowsStatusGet(),
        api.apiFlowsSeriesGet({ minutes }),
        api.apiFlowsSankeyGet({ dimensions: sankeyDimensions(view).join(','), minutes, limit: 15 }),
        api.apiFlowsTopGet({ dimension, minutes, limit: 15 }),
        api.apiFlowsGet({ minutes, address: debouncedAddress || undefined, limit: 500 }),
      ])
      setData({ status, series, sankey, top: top.entries, flows: recent.flows })
      setError(null)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setLoading(false)
    }
  }, [minutes, view, dimension, debouncedAddress])

  useEffect(() => {
    const id = setTimeout(() => setDebouncedAddress(address), 300)
    return () => clearTimeout(id)
  }, [address])

  useEffect(() => {
    void refresh()
    const id = setInterval(() => { void refresh() }, REFRESH_MS)
    return () => clearInterval(id)
  }, [refresh])

  const chart = useMemo(() => data ? pivotSeries(data.series) : { rows: [], ifaces: [] }, [data])
  const series = chart.ifaces.map((iface, i) => ({ dataKey: iface, label: iface === 'local' ? iface : ifaceLabel(iface), color: SERIES_CYCLE[i % SERIES_CYCLE.length] }))

  useEffect(() => {
    onActionChange(
      <div className="flex items-center gap-2">
        <Select value={String(periodIdx)} onValueChange={(v) => setPeriodIdx(Number(v))}>
          <SelectTrigger className="w-24" aria-label="Period">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {FLOW_PERIODS.map((p, i) => <SelectItem key={p.label} value={String(i)}>{p.label}</SelectItem>)}
          </SelectContent>
        </Select>
        <ReloadButton onClick={() => { void refresh() }} loading={loading} />
      </div>
    )
  }, [periodIdx, loading, refresh, onActionChange])

  if (!data && loading) return <Spinner />

  if (!data) {
    return (
      <EmptyState
        icon={<CircleAlert />}
        title="Flows Unavailable"
        message={error ?? undefined}
        action={<Button variant="outline" onClick={() => { void refresh() }}>Retry</Button>}
      />
    )
  }

  if (!data.status.enabled && data.status.stored === 0) {
    return (
      <EmptyState
        icon={<ArrowDownUp />}
        title="Flow Sampling Off"
        message="Sampled flows are exported over sFlow and kept here"
        action={<Button variant="outline" asChild><Link to="/system?system-config=monitoring">Configure…</Link></Button>}
      />
    )
  }

  return (
    <div className="space-y-6">
      {error && <NoticeBanner intent="danger">{error}</NoticeBanner>}
      {data.status.error && <NoticeBanner intent="danger"><span className="break-all">{data.status.error}</span></NoticeBanner>}

      <StatStrip
        className="grid-cols-1 sm:grid-cols-3 lg:grid-cols-3"
        items={[
          { key: 'sampling', icon: Gauge, label: 'Sampling', value: data.status.sampling ? `1:${data.status.sampling}` : '-', caption: data.status.running ? 'Agent running' : 'Agent stopped', warn: data.status.enabled && !data.status.running },
          { key: 'stored', icon: Database, label: 'Stored Flows', value: data.status.stored.toLocaleString(), caption: `${data.status.samples.toLocaleString()} samples since start` },
          { key: 'datagrams', icon: Send, label: 'sFlow Datagrams', value: datagramsSent(data.status), caption: data.status.collectors.length === 1 ? '1 collector' : `${data.status.collectors.length} collectors` },
        ]}
      />

      <FlowCollectors status={data.status} />

      <TableGroup title="Traffic Flow" header={<SankeyViewSelect value={view} onChange={setView} />}>
        <Card className="p-4">
          <FlowSankey paths={data.sankey.paths} dimensions={data.sankey.dimensions} total={data.sankey.total} names={data.sankey.names} ifaceLabel={ifaceLabel} />
        </Card>
      </TableGroup>

      <TableGroup title="Traffic by Input Interface" header={<Legend items={series.map((s) => ({ color: s.color, label: s.label }))} />}>
        <Card className="p-4">
          <TimeSeriesChart data={chart.rows} series={series} yFormatter={fmtBitrate} height={220} />
        </Card>
      </TableGroup>

      <TableGroup title="Top Traffic" header={<FlowDimensionSelect value={dimension} onChange={setDimension} />}>
        <FlowTopTable dimension={dimension} entries={data.top} ifaceLabel={ifaceLabel} />
      </TableGroup>

      <FlowRecentTable flows={data.flows} address={address} onAddressChange={setAddress} ifaceLabel={ifaceLabel} />
    </div>
  )
}
