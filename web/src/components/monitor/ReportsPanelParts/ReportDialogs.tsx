import { PERIOD_OPTIONS, type ReportPeriod } from '@/components/reports/reportFormat'
import { validateAddress } from '@/components/reports/recipients'
import { api } from '@/lib/client'
import { Button, Checkbox, Dialog, EmptyState, Label, NoticeBanner, Segmented, Spinner, TagInput } from 'cheval-ui'
import { useEffect, useState } from 'react'

type GenerateDialogShape = {
  open: boolean
  mailConfigured: boolean
  onClose: () => void
  onGenerated: (id: number) => void
}

export function GenerateDialog({ open, mailConfigured, onClose, onGenerated }: GenerateDialogShape) {
  const [period, setPeriod] = useState<ReportPeriod>('daily')
  const [send, setSend] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (open) setError(null)
  }, [open])

  const generate = async () => {
    setBusy(true)
    setError(null)
    try {
      const { id } = await api.apiReportsGeneratePost({ TypesGenerateReportRequest: { period, send: send && mailConfigured } })
      onGenerated(id)
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Generate Report"
      description="Builds the last complete period from stored traffic"
      footer={(
        <>
          <Button variant="outline" onClick={onClose}>Cancel</Button>
          <Button variant="suggested" onClick={() => { void generate() }} busy={busy} disabled={busy}>Generate</Button>
        </>
      )}
    >
      <div className="space-y-4">
        <Segmented label="Period" value={period} onChange={setPeriod} options={PERIOD_OPTIONS} />
        <div className="flex items-center gap-2">
          <Checkbox id="report-send" checked={send && mailConfigured} disabled={!mailConfigured} onCheckedChange={setSend} />
          <Label htmlFor="report-send" className={mailConfigured ? undefined : 'text-muted-foreground'}>
            {mailConfigured ? 'Mail it to the configured recipients' : 'Mail it (outgoing mail is not configured)'}
          </Label>
        </div>
        {error && <NoticeBanner intent="danger"><span className="break-words">{error}</span></NoticeBanner>}
      </div>
    </Dialog>
  )
}

type SendToDialogShape = {
  reportId: number | null
  recipients: string[]
  onClose: () => void
  onSent: () => void
}

export function SendToDialog({ reportId, recipients, onClose, onSent }: SendToDialogShape) {
  const [to, setTo] = useState<string[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const recipientKey = recipients.join('\n')

  useEffect(() => {
    if (reportId === null) return
    setTo(recipientKey ? recipientKey.split('\n') : [])
    setError(null)
  }, [reportId, recipientKey])

  const send = async () => {
    if (reportId === null) return
    setBusy(true)
    setError(null)
    try {
      await api.apiReportsIdSendPost({ id: reportId, TypesSendMailRequest: { to } })
      onSent()
    } catch (e) {
      setError((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog
      open={reportId !== null}
      onClose={onClose}
      title="Send Report"
      footer={(
        <>
          <Button variant="outline" onClick={onClose}>Cancel</Button>
          <Button variant="suggested" onClick={() => { void send() }} busy={busy} disabled={busy || to.length === 0}>Send</Button>
        </>
      )}
    >
      <div className="space-y-4">
        <TagInput title="Recipients" label="Recipients" values={to} onChange={setTo} validate={validateAddress} placeholder="noc@example.com" mono />
        {error && <NoticeBanner intent="danger"><span className="break-words">{error}</span></NoticeBanner>}
      </div>
    </Dialog>
  )
}

type EmailPreviewDialogShape = {
  reportId: number | null
  onClose: () => void
}

export function EmailPreviewDialog({ reportId, onClose }: EmailPreviewDialogShape) {
  const [html, setHtml] = useState<string | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (reportId === null) return
    let current = true
    setHtml(null)
    setError(null)
    api.apiReportsIdEmailGet({ id: reportId })
      .then((body) => { if (current) setHtml(String(body)) })
      .catch((e: Error) => { if (current) setError(e.message) })
    return () => { current = false }
  }, [reportId])

  return (
    <Dialog open={reportId !== null} onClose={onClose} title="Email Preview" size="2xl" footer={<Button variant="outline" onClick={onClose}>Close</Button>}>
      {error && <EmptyState title="Preview Unavailable" message={error} />}
      {!error && html === null && <Spinner />}
      {!error && html !== null && (
        <iframe title="Report email" sandbox="" srcDoc={html} className="block h-[70dvh] w-full rounded-[var(--radius-control)] border border-border" />
      )}
    </Dialog>
  )
}
