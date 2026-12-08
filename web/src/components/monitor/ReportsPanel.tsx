import type { TypesReportDetail as ReportDetailData, TypesReportsResponse as ReportsResponse, TypesReportSummary as ReportSummary } from '@/api'
import { EmailPreviewDialog, GenerateDialog, SendToDialog } from '@/components/monitor/ReportsPanelParts/ReportDialogs'
import { ReportDetail } from '@/components/monitor/ReportsPanelParts/ReportDetail'
import { OnActionChange } from '@/components/monitor/shared'
import { dateTime, deliveryChip, fmtBps, fromUnix, PERIOD_OPTIONS, periodLabel, rangeLabel, type ReportPeriod } from '@/components/reports/reportFormat'
import { TestMailDialog } from '@/components/reports/TestMailDialog'
import { api, apiRequest } from '@/lib/client'
import { Button, EmptyState, fmtBytes, NoticeBanner, ReloadButton, Segmented, Sheet, Spinner, StatusChip, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { CircleAlert, FileChartColumn } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { Link } from 'react-router-dom'
import { toast } from 'sonner'

const REFRESH_MS = 30_000

type PeriodFilter = 'all' | ReportPeriod

type FilterOption = { value: PeriodFilter; label: string }

const FILTERS: FilterOption[] = [{ value: 'all', label: 'All' }, ...PERIOD_OPTIONS]

const NO_RECIPIENTS: string[] = []

type ReportsPanelShape = { onActionChange: OnActionChange }

type ReportRowShape = { report: ReportSummary; selected: boolean; onSelect: (id: number) => void }

function ReportRow({ report, selected, onSelect }: ReportRowShape) {
  const chip = deliveryChip(report.status)
  const range = rangeLabel(report.period, fromUnix(report.start), fromUnix(report.end))
  return (
    <TableRow openLabel={`${periodLabel(report.period)} report, ${range}`} selected={selected} onClick={() => onSelect(report.id)}>
      <TableCell data-title>
        <span className="font-medium">{periodLabel(report.period)}</span>
        <span className="text-muted-foreground">, {range}</span>
      </TableCell>
      <TableCell className="whitespace-nowrap text-muted-foreground">{dateTime(report.created_at)}</TableCell>
      <TableCell className="text-right tabular-nums">{fmtBytes(report.bytes)}</TableCell>
      <TableCell className="text-right tabular-nums">{fmtBps(report.peak_bps)}</TableCell>
      <TableCell>
        <span className="flex flex-wrap items-center gap-1.5">
          <StatusChip intent={chip.intent} label={chip.label} />
          {report.limit_hit && <StatusChip intent="danger" label="Limit Reached" />}
        </span>
      </TableCell>
    </TableRow>
  )
}

export function ReportsPanel({ onActionChange }: ReportsPanelShape) {
  const [filter, setFilter] = useState<PeriodFilter>('all')
  const [data, setData] = useState<ReportsResponse | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(true)
  const [params] = useSearchParams()
  const [selectedId, setSelectedId] = useState<number | null>(() => Number(params.get('report')) || null)
  const [detail, setDetail] = useState<ReportDetailData | null>(null)
  const [detailError, setDetailError] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [testOpen, setTestOpen] = useState(false)
  const [generateOpen, setGenerateOpen] = useState(false)
  const [sendToId, setSendToId] = useState<number | null>(null)
  const [previewId, setPreviewId] = useState<number | null>(null)

  const refresh = useCallback(async () => {
    setLoading(true)
    try {
      setData(await api.apiReportsGet({ period: filter === 'all' ? undefined : filter }))
      setError(null)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setLoading(false)
    }
  }, [filter])

  const loadDetail = useCallback(async (id: number) => {
    setDetailError(null)
    try {
      setDetail(await apiRequest<ReportDetailData>(`/api/reports/${id}`))
    } catch (e) {
      setDetailError((e as Error).message)
    }
  }, [])

  useEffect(() => {
    void refresh()
    const id = setInterval(() => { void refresh() }, REFRESH_MS)
    return () => clearInterval(id)
  }, [refresh])

  useEffect(() => {
    setDetail(null)
    if (selectedId !== null) void loadDetail(selectedId)
  }, [selectedId, loadDetail])

  const mailConfigured = !!data?.mail_configured
  const recipients = data?.recipients ?? NO_RECIPIENTS

  useEffect(() => {
    onActionChange(
      <div className="flex items-center gap-2">
        <ReloadButton onClick={() => { void refresh() }} loading={loading} />
        <Button variant="ghost" onClick={() => setTestOpen(true)} disabled={!mailConfigured}>Send Test Mail…</Button>
        <Button variant="suggested" onClick={() => setGenerateOpen(true)}>Generate…</Button>
      </div>
    )
  }, [loading, refresh, mailConfigured, onActionChange])

  const resend = async () => {
    if (selectedId === null) return
    setBusy(true)
    try {
      await api.apiReportsIdSendPost({ id: selectedId, TypesSendMailRequest: {} })
      toast.success('Report queued for the configured recipients')
      void loadDetail(selectedId)
      void refresh()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const openSendTo = () => { const id = selectedId; setSelectedId(null); setSendToId(id) }
  const openPreview = () => { const id = selectedId; setSelectedId(null); setPreviewId(id) }
  const handleSent = () => { setSendToId(null); toast.success('Report queued'); void refresh() }

  const handleGenerated = (id: number) => {
    setGenerateOpen(false)
    toast.success('Report generated')
    void refresh()
    setSelectedId(id)
  }

  const reports = data?.reports ?? []
  const selectedSummary = reports.find((r) => r.id === selectedId)
  const filterLabel = FILTERS.find((f) => f.value === filter)?.label.toLowerCase()

  const content = () => {
    if (!data && loading) return <Spinner />
    if (!data) {
      return <EmptyState icon={<CircleAlert />} title="Reports Unavailable" message={error ?? undefined} action={<Button variant="outline" onClick={() => { void refresh() }}>Retry</Button>} />
    }
    if (reports.length === 0 && filter === 'all') {
      return (
        <EmptyState
          icon={<FileChartColumn />}
          title="No Reports"
          message="Reports are built after the first complete day, week or month once enabled in General › Monitoring"
          action={<Button variant="outline" asChild><Link to="/system?system-config=monitoring">Configure…</Link></Button>}
        />
      )
    }
    if (reports.length === 0) return <EmptyState title="No Reports" message={`No ${filterLabel} reports yet`} />
    return (
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Period</TableHead>
            <TableHead priority={3}>Generated</TableHead>
            <TableHead className="text-right">Traffic</TableHead>
            <TableHead className="text-right" priority={2}>Peak</TableHead>
            <TableHead>Status</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {reports.map((r) => <ReportRow key={r.id} report={r} selected={selectedId === r.id} onSelect={setSelectedId} />)}
        </TableBody>
      </Table>
    )
  }

  return (
    <div className="space-y-6">
      {data && error && <NoticeBanner intent="danger">{error}</NoticeBanner>}
      {data && !mailConfigured && reports.length > 0 && (
        <NoticeBanner intent="info" actions={<Button variant="outline" size="sm" asChild><Link to="/system?system-config=notifications">Configure…</Link></Button>}>
          Outgoing mail is not configured
        </NoticeBanner>
      )}

      <TableGroup title="Reports" header={<Segmented label="Period" value={filter} onChange={setFilter} options={FILTERS} />}>
        {content()}
      </TableGroup>

      <Sheet open={selectedId !== null} onClose={() => setSelectedId(null)} title={selectedSummary ? `${periodLabel(selectedSummary.period)} Report` : 'Traffic Report'} inspector dirty={false}>
        {selectedId !== null && (
          <ReportDetail
            detail={detail}
            error={detailError}
            mailConfigured={mailConfigured}
            busy={busy}
            onRetry={() => { void loadDetail(selectedId) }}
            onResend={() => { void resend() }}
            onSendTo={openSendTo}
            onPreview={openPreview}
          />
        )}
      </Sheet>

      <TestMailDialog open={testOpen} onClose={() => setTestOpen(false)} recipients={recipients} />
      <GenerateDialog open={generateOpen} mailConfigured={mailConfigured} onClose={() => setGenerateOpen(false)} onGenerated={handleGenerated} />
      <SendToDialog reportId={sendToId} recipients={recipients} onClose={() => setSendToId(null)} onSent={handleSent} />
      <EmailPreviewDialog reportId={previewId} onClose={() => setPreviewId(null)} />
    </div>
  )
}
