import type { ReportsPoint as Point } from '@/api'
import { C } from '@/components/monitor/shared'

const WIDTH = 288
const HEIGHT = 48

type WatchSparklineShape = { points: Point[]; label: string }

function path(points: Point[], value: (p: Point) => number, peak: number, start: number, span: number): string {
  return points
    .map((p, i) => {
      const x = span > 0 ? ((p.ts - start) / span) * WIDTH : (i / Math.max(1, points.length - 1)) * WIDTH
      const y = HEIGHT - (peak > 0 ? (value(p) / peak) * (HEIGHT - 2) : 0) - 1
      return `${i === 0 ? 'M' : 'L'}${x.toFixed(1)},${y.toFixed(1)}`
    })
    .join(' ')
}

function inRate(p: Point): number {
  return p.in_bps
}

function outRate(p: Point): number {
  return p.out_bps
}

export function WatchSparkline({ points, label }: WatchSparklineShape) {
  if (points.length < 2) return <div className="flex h-12 items-center text-xs text-muted-foreground">No samples in the last 24 h</div>
  const peak = Math.max(0, ...points.map((p) => Math.max(p.in_bps, p.out_bps)))
  const start = points[0].ts
  const span = points[points.length - 1].ts - start

  return (
    <svg role="img" aria-label={label} viewBox={`0 0 ${WIDTH} ${HEIGHT}`} preserveAspectRatio="none" className="block h-12 w-full rounded-[var(--radius-control)] bg-muted/40">
      <path d={path(points, inRate, peak, start, span)} fill="none" stroke={C.rx} strokeWidth={1.5} vectorEffect="non-scaling-stroke" />
      <path d={path(points, outRate, peak, start, span)} fill="none" stroke={C.tx} strokeWidth={1.5} vectorEffect="non-scaling-stroke" />
    </svg>
  )
}
