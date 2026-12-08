import type { ReportsLiveWatch as LiveWatch, TypesWatchesResponse as WatchesResponse } from '@/api'
import { C, Legend } from '@/components/monitor/shared'
import { directionLabels, fmtBps, fromUnix, percentileLabel } from '@/components/reports/reportFormat'
import { WatchSparkline } from '@/components/reports/WatchSparkline'
import { WatchUsageBar } from '@/components/reports/WatchUsageBar'
import { apiRequest } from '@/lib/client'
import { Card, CardContent, CardHeader, CardTitle, TableGroup } from 'cheval-ui'
import { useCallback, useEffect, useState } from 'react'

const REFRESH_MS = 60_000

type WatchCardShape = { live: LiveWatch }

type RateShape = { label: string; value: string; color: string }

function Rate({ label, value, color }: RateShape) {
  return (
    <div className="min-w-0">
      <dt className="flex items-center gap-1.5 truncate text-xs text-muted-foreground">
        <span className="h-2 w-2 shrink-0 rounded-full" style={{ background: color }} />
        {label}
      </dt>
      <dd className="truncate text-sm font-medium tabular-nums">{value}</dd>
    </div>
  )
}

function WatchCard({ live }: WatchCardShape) {
  const { watch } = live
  const labels = directionLabels(watch.interface, watch.peer)
  const thresholds = watch.thresholds ?? []

  return (
    <Card>
      <CardHeader className="pb-3">
        <CardTitle className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 text-sm">
          <span>{watch.name}</span>
          <span className="font-mono text-xs font-normal text-muted-foreground">{watch.peer ? `${watch.interface} ↔ ${watch.peer}` : watch.interface}</span>
        </CardTitle>
      </CardHeader>
      <CardContent className="space-y-4">
        <dl className="grid grid-cols-2 gap-x-4 gap-y-3">
          <Rate label={labels.forward} value={fmtBps(live.current_in_bps)} color={C.rx} />
          <Rate label={labels.reverse} value={fmtBps(live.current_out_bps)} color={C.tx} />
        </dl>
        <WatchSparkline points={live.history ?? []} label={`${watch.name} over the last 24 h`} />
        {(watch.limit_mbps ?? 0) > 0 ? (
          <WatchUsageBar name={watch.name} percentile={watch.percentile} pctIn={watch.percentile_in_bps} pctOut={watch.percentile_out_bps} limitMbps={watch.limit_mbps ?? 0} thresholds={thresholds} labels={labels} />
        ) : (
          <div className="flex flex-wrap gap-x-3 text-xs text-muted-foreground tabular-nums">
            <span>{percentileLabel(watch.percentile)}</span>
            <span>{labels.forward} {fmtBps(watch.percentile_in_bps)}</span>
            <span>{labels.reverse} {fmtBps(watch.percentile_out_bps)}</span>
          </div>
        )}
      </CardContent>
    </Card>
  )
}

function monthCaption(watches: LiveWatch[]): string {
  const start = watches[0]?.month_start
  if (!start) return 'Month to date'
  return `Month to date since ${fromUnix(start).toLocaleDateString(undefined, { day: 'numeric', month: 'short' })}`
}

export function WatchedFlows() {
  const [watches, setWatches] = useState<LiveWatch[]>([])

  const refresh = useCallback(async () => {
    try {
      const data = await apiRequest<WatchesResponse>('/api/reports/watches')
      setWatches(data?.watches ?? [])
    } catch {
      setWatches([])
    }
  }, [])

  useEffect(() => {
    void refresh()
    const id = setInterval(() => { void refresh() }, REFRESH_MS)
    return () => clearInterval(id)
  }, [refresh])

  if (watches.length === 0) return null

  return (
    <TableGroup title="Watched Flows" description={monthCaption(watches)} header={<Legend items={[{ color: C.rx, label: 'In' }, { color: C.tx, label: 'Out' }]} />}>
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {watches.map((live) => <WatchCard key={live.watch.name} live={live} />)}
      </div>
    </TableGroup>
  )
}
