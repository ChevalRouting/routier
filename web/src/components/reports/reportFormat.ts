import { fmtBitrate, type StatusIntent } from 'cheval-ui'

export type ReportPeriod = 'daily' | 'weekly' | 'monthly'

export type UsageLevel = 'normal' | 'warning' | 'critical'

type ChipShape = { intent: StatusIntent; label: string }

type ThresholdLike = { percent: number; reached: boolean }

type PeriodOption = { value: ReportPeriod; label: string }

export const PERIOD_OPTIONS: PeriodOption[] = [
  { value: 'daily', label: 'Daily' },
  { value: 'weekly', label: 'Weekly' },
  { value: 'monthly', label: 'Monthly' },
]

const DELIVERY: Record<string, ChipShape> = {
  sent: { intent: 'success', label: 'Sent' },
  failed: { intent: 'danger', label: 'Failed' },
  partial: { intent: 'warning', label: 'Partly Sent' },
  pending: { intent: 'info', label: 'Pending' },
  not_sent: { intent: 'neutral', label: 'Not Sent' },
}

export function fmtBps(bits: number): string {
  return fmtBitrate((bits || 0) / 8)
}

const ORDINAL_SUFFIX: Record<number, string> = { 1: 'st', 2: 'nd', 3: 'rd' }

export function ordinal(n: number): string {
  const tens = n % 100
  if (tens >= 11 && tens <= 13) return `${n}th`
  return `${n}${ORDINAL_SUFFIX[n % 10] ?? 'th'}`
}

export function percentileLabel(percentile?: number): string {
  return `${ordinal(percentile || 95)} percentile`
}

export function fmtMbps(mbps: number): string {
  return fmtBps(mbps * 1e6)
}

export function periodLabel(period: string): string {
  return PERIOD_OPTIONS.find((option) => option.value === period)?.label ?? period
}

export function deliveryChip(status: string): ChipShape {
  return DELIVERY[status] ?? { intent: 'neutral', label: status }
}

function day(date: Date): string {
  return date.toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
}

const HALF_DAY_MS = 12 * 3600 * 1000

export function rangeLabel(period: string, start: Date, end: Date): string {
  const first = new Date(start.getTime() + HALF_DAY_MS)
  const last = new Date(end.getTime() - HALF_DAY_MS)
  if (period === 'monthly') return first.toLocaleDateString(undefined, { month: 'long', year: 'numeric' })
  if (period === 'daily' || day(first) === day(last)) return day(first)
  return `${day(first)} to ${day(last)}`
}

export function fromUnix(seconds: number): Date {
  return new Date(seconds * 1000)
}

export function dateTime(value: Date | string | number): string {
  const date = value instanceof Date ? value : typeof value === 'number' ? fromUnix(value) : new Date(value)
  if (Number.isNaN(date.getTime()) || date.getFullYear() < 1971) return '-'
  return date.toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
}

export function usagePercent(bps: number, limitMbps: number): number {
  return limitMbps > 0 ? (bps / (limitMbps * 1e6)) * 100 : 0
}

export function usageLevel(percent: number, thresholds: ThresholdLike[]): UsageLevel {
  if (percent >= 100) return 'critical'
  return thresholds.some((t) => t.reached) ? 'warning' : 'normal'
}

export function change(current: number, previous: number): string | null {
  if (!previous) return null
  const delta = Math.round(((current - previous) / previous) * 100)
  return `${delta > 0 ? '+' : ''}${delta} % vs previous`
}

export type DirectionLabels = { forward: string; reverse: string }

export function directionLabels(iface: string, peer?: string): DirectionLabels {
  if (!peer) return { forward: 'In', reverse: 'Out' }
  return { forward: `${iface} → ${peer}`, reverse: `${peer} → ${iface}` }
}
