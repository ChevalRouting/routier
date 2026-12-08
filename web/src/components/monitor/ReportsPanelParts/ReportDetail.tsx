import type { ReportsReport as Report, ReportsWatch as Watch, TypesReportDelivery as Delivery, TypesReportDetail as Detail } from '@/api'
import { serviceLabel } from '@/components/monitor/FlowsPanelParts/flowFormat'
import { change, dateTime, deliveryChip, directionLabels, fmtBps, fmtMbps, percentileLabel, periodLabel, rangeLabel } from '@/components/reports/reportFormat'
import { WatchUsageBar } from '@/components/reports/WatchUsageBar'
import { Button, DetailAction, DetailActions, DetailHeader, DetailRow, DetailSection, EmptyState, fmtBytes, Spinner, StatusChip } from 'cheval-ui'
import { Eye, Send, SendHorizontal } from 'lucide-react'

type ReportDetailShape = {
  detail: Detail | null
  error: string | null
  mailConfigured: boolean
  busy: boolean
  onRetry: () => void
  onResend: () => void
  onSendTo: () => void
  onPreview: () => void
}

type ListRowShape = { label: string; value: string; mono?: boolean }

type ListRowsShape = { rows: ListRowShape[]; empty: string }

type WatchSectionShape = { watch: Watch }

type DeliveryRowShape = { delivery: Delivery }

function share(bytes: number, total: number): string {
  return total > 0 ? `${Math.round((bytes / total) * 100)} %` : '-'
}

function withChange(value: string, current: number, previous?: number): string {
  const delta = previous === undefined ? null : change(current, previous)
  return delta ? `${value} (${delta})` : value
}

function familySplit(report: Report): string {
  const families = report.families ?? []
  const total = families.reduce((sum, f) => sum + f.bytes, 0)
  if (families.length === 0 || total === 0) return '-'
  return families
    .slice()
    .sort((a, b) => a.family - b.family)
    .map((f) => `IPv${f.family} ${fmtBytes(f.bytes)} (${share(f.bytes, total)})`)
    .join(', ')
}

function speakerLabel(address: string, name: string): string {
  return name ? `${name} (${address})` : address
}

function ListRows({ rows, empty }: ListRowsShape) {
  if (rows.length === 0) return <DetailRow label={empty}>-</DetailRow>
  return <>{rows.map((row) => <DetailRow key={row.label} label={row.label} mono={row.mono}>{row.value}</DetailRow>)}</>
}

function WatchSection({ watch }: WatchSectionShape) {
  const labels = directionLabels(watch.interface, watch.peer)
  const thresholds = watch.thresholds ?? []
  const total = watch.forward + watch.reverse
  return (
    <DetailSection title={watch.name}>
      <DetailRow label="Interface" mono>{watch.peer ? `${watch.interface} ↔ ${watch.peer}` : watch.interface}</DetailRow>
      <DetailRow label={labels.forward}>{fmtBytes(watch.forward)}</DetailRow>
      <DetailRow label={labels.reverse}>{fmtBytes(watch.reverse)}</DetailRow>
      <DetailRow label="Total">{withChange(fmtBytes(total), total, watch.previous || undefined)}</DetailRow>
      <DetailRow label="Peak">{watch.peak_bps > 0 ? `${fmtBps(watch.peak_bps)} at ${dateTime(watch.peak_at)}` : '-'}</DetailRow>
      {(watch.limit_mbps ?? 0) > 0 ? (
        <div className="px-4 py-3">
          <WatchUsageBar name={watch.name} percentile={watch.percentile} pctIn={watch.percentile_in_bps} pctOut={watch.percentile_out_bps} limitMbps={watch.limit_mbps ?? 0} thresholds={thresholds} labels={labels} />
        </div>
      ) : (
        <>
          <DetailRow label={`${percentileLabel(watch.percentile)}, ${labels.forward}`}>{fmtBps(watch.percentile_in_bps)}</DetailRow>
          <DetailRow label={`${percentileLabel(watch.percentile)}, ${labels.reverse}`}>{fmtBps(watch.percentile_out_bps)}</DetailRow>
        </>
      )}
      {(watch.limit_mbps ?? 0) > 0 && <DetailRow label="Limit">{fmtMbps(watch.limit_mbps ?? 0)}</DetailRow>}
      {(watch.speakers ?? []).slice(0, 5).map((s) => (
        <DetailRow key={s.address} label={speakerLabel(s.address, s.name ?? '')} mono>{fmtBytes(s.sent + s.recv)}</DetailRow>
      ))}
    </DetailSection>
  )
}

function deliveryLabel(delivery: Delivery): string {
  const when = delivery.sent_at > 0 ? dateTime(delivery.sent_at) : dateTime(delivery.created_at)
  return delivery.error ? `${when}: ${delivery.error}` : when
}

function DeliveryRow({ delivery }: DeliveryRowShape) {
  const chip = deliveryChip(delivery.status)
  return (
    <DetailRow label={delivery.recipient} mono>
      <span className="flex flex-col items-end gap-1 text-right">
        <StatusChip intent={chip.intent} label={chip.label} />
        <span className="break-words text-xs text-muted-foreground">{deliveryLabel(delivery)}</span>
      </span>
    </DetailRow>
  )
}

export function ReportDetail({ detail, error, mailConfigured, busy, onRetry, onResend, onSendTo, onPreview }: ReportDetailShape) {
  if (error) return <EmptyState title="Report Unavailable" message={error} action={<Button variant="outline" onClick={onRetry}>Retry</Button>} />
  if (!detail) return <Spinner />

  const { report } = detail
  const chip = deliveryChip(detail.status)
  const previous = report.previous ?? undefined
  const totalBytes = report.totals.bytes
  const interfaces = (report.interfaces ?? []).map((i) => ({ label: i.name, value: `in ${fmtBytes(i.in)}, out ${fmtBytes(i.out)}`, mono: true }))
  const pairs = (report.pairs ?? []).map((p) => ({ label: `${p.from} → ${p.to || 'router'}`, value: fmtBytes(p.bytes), mono: true }))
  const services = (report.services ?? []).map((s) => ({ label: serviceLabel(`${s.proto}/${s.port}`), value: `${fmtBytes(s.bytes)} (${share(s.bytes, totalBytes)})`, mono: true }))
  const speakers = (report.speakers ?? []).map((s) => ({ label: speakerLabel(s.address, s.name ?? ''), value: `sent ${fmtBytes(s.sent)}, received ${fmtBytes(s.recv)}`, mono: true }))

  return (
    <>
      <DetailHeader subtitle={`${periodLabel(report.period)}, ${rangeLabel(report.period, new Date(report.start), new Date(report.end))}`} status={<StatusChip intent={chip.intent} label={chip.label} />} />
      <DetailSection>
        <DetailRow label="Traffic">{withChange(fmtBytes(totalBytes), totalBytes, previous?.bytes)}</DetailRow>
        <DetailRow label="Peak">{report.totals.peak_bps > 0 ? `${fmtBps(report.totals.peak_bps)} at ${dateTime(report.totals.peak_at)}` : '-'}</DetailRow>
        <DetailRow label="IPv4 / IPv6">{familySplit(report)}</DetailRow>
        <DetailRow label="Speakers">{withChange(report.totals.speakers.toLocaleString(), report.totals.speakers, previous?.speakers)}</DetailRow>
        <DetailRow label="Packets">{report.totals.packets.toLocaleString()}</DetailRow>
        <DetailRow label="Sampling" mono>{report.sampling > 0 ? `1:${report.sampling}` : '-'}</DetailRow>
        <DetailRow label="Generated">{dateTime(detail.created_at)}</DetailRow>
      </DetailSection>

      {(report.watches ?? []).map((watch) => <WatchSection key={watch.name} watch={watch} />)}

      <DetailSection title="Top Speakers"><ListRows rows={speakers} empty="No speakers" /></DetailSection>
      <DetailSection title="Interfaces"><ListRows rows={interfaces} empty="No interface traffic" /></DetailSection>
      <DetailSection title="Interface Pairs"><ListRows rows={pairs} empty="No sampled flows" /></DetailSection>
      <DetailSection title="Services"><ListRows rows={services} empty="No sampled flows" /></DetailSection>

      <DetailSection title="Deliveries">
        {(detail.deliveries ?? []).length === 0
          ? <DetailRow label="Not sent">-</DetailRow>
          : detail.deliveries.map((d) => <DeliveryRow key={d.id} delivery={d} />)}
      </DetailSection>

      <DetailActions>
        <DetailAction icon={<Send className="h-4 w-4" aria-hidden="true" />} disabled={busy || !mailConfigured} onClick={onResend}>Resend</DetailAction>
        <DetailAction icon={<SendHorizontal className="h-4 w-4" aria-hidden="true" />} disabled={busy || !mailConfigured} onClick={onSendTo}>Send To…</DetailAction>
        <DetailAction icon={<Eye className="h-4 w-4" aria-hidden="true" />} onClick={onPreview}>Preview Email…</DetailAction>
      </DetailActions>
    </>
  )
}
