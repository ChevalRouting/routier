import type { ReportsThreshold as Threshold } from '@/api'
import { cn } from '@/lib/utils'
import { type DirectionLabels, fmtBps, fmtMbps, percentileLabel, usageLevel, usagePercent, type UsageLevel } from './reportFormat'

type WatchUsageBarShape = {
  name: string
  percentile?: number
  pctIn: number
  pctOut: number
  limitMbps: number
  thresholds: Threshold[]
  labels: DirectionLabels
}

const FILL: Record<UsageLevel, string> = {
  normal: 'bg-primary',
  warning: 'bg-warning',
  critical: 'bg-danger',
}

const TEXT: Record<UsageLevel, string> = {
  normal: 'text-muted-foreground',
  warning: 'text-warning',
  critical: 'text-danger',
}

function tickClass(threshold: Threshold): string {
  if (!threshold.reached) return 'bg-muted-foreground/40'
  return threshold.percent >= 100 ? 'bg-danger' : 'bg-warning'
}

export function WatchUsageBar({ name, percentile, pctIn, pctOut, limitMbps, thresholds, labels }: WatchUsageBarShape) {
  const billed = Math.max(pctIn, pctOut)
  const percent = usagePercent(billed, limitMbps)
  const title = percentileLabel(percentile)
  const level = usageLevel(percent, thresholds)
  const scale = Math.max(100, percent, ...thresholds.map((t) => t.percent))
  const position = (value: number) => `${Math.min(100, (value / scale) * 100)}%`

  return (
    <div className="space-y-1.5">
      <div className="flex flex-wrap items-baseline justify-between gap-x-3 text-xs">
        <span className="text-muted-foreground">{title}</span>
        <span className={cn('tabular-nums', TEXT[level])}>
          {fmtBps(billed)} of {fmtMbps(limitMbps)} ({Math.floor(percent)} %)
        </span>
      </div>
      <div
        role="meter"
        aria-label={`${name} ${title}`}
        aria-valuemin={0}
        aria-valuemax={scale}
        aria-valuenow={Math.round(percent)}
        aria-valuetext={`${Math.round(percent)} % of the limit`}
        className="relative h-2 w-full rounded-full bg-muted"
      >
        <div className={cn('h-full rounded-full', FILL[level])} style={{ width: position(percent) }} />
        {thresholds.map((t) => (
          <span key={t.percent} aria-hidden="true" className={cn('absolute -top-1 h-4 w-0.5 rounded-full', tickClass(t))} style={{ left: position(t.percent) }} />
        ))}
      </div>
      <div className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted-foreground tabular-nums">
        <span>{labels.forward} {fmtBps(pctIn)}</span>
        <span>{labels.reverse} {fmtBps(pctOut)}</span>
        {thresholds.map((t) => (
          <span key={t.percent} className={cn(t.reached && (t.percent >= 100 ? 'text-danger' : 'text-warning'))}>
            {t.percent} %{t.reached ? ' reached' : ''}
          </span>
        ))}
      </div>
    </div>
  )
}
