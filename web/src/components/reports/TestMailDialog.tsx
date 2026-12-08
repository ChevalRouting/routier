import { api } from '@/lib/client'
import { Button, Dialog, NoticeBanner, TagInput } from 'cheval-ui'
import { useEffect, useState } from 'react'
import { validateAddress } from './recipients'

type TestMailDialogShape = {
  open: boolean
  onClose: () => void
  recipients: string[]
}

type TestResult = { ok: boolean; message: string }

export function TestMailDialog({ open, onClose, recipients }: TestMailDialogShape) {
  const [to, setTo] = useState<string[]>(recipients)
  const [sending, setSending] = useState(false)
  const [result, setResult] = useState<TestResult | null>(null)

  const recipientKey = recipients.join('\n')

  useEffect(() => {
    if (!open) return
    setTo(recipientKey ? recipientKey.split('\n') : [])
    setResult(null)
  }, [open, recipientKey])

  const send = async () => {
    setSending(true)
    setResult(null)
    try {
      await api.apiNotificationsTestPost({ TypesSendMailRequest: { to: to.length > 0 ? to : undefined } })
      setResult({ ok: true, message: `Mail server accepted the test mail for ${to.length > 0 ? to.join(', ') : 'the configured recipients'}` })
    } catch (e) {
      setResult({ ok: false, message: (e as Error).message })
    } finally {
      setSending(false)
    }
  }

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="Send Test Mail"
      description="Uses the applied mail settings, not unapplied draft changes"
      footer={(
        <>
          <Button variant="outline" onClick={onClose}>{result ? 'Close' : 'Cancel'}</Button>
          <Button variant="suggested" onClick={() => { void send() }} busy={sending} disabled={sending}>Send</Button>
        </>
      )}
    >
      <div className="space-y-4">
        <TagInput
          title="Recipients"
          label="Recipients"
          help="Empty sends to the configured recipients"
          values={to}
          onChange={setTo}
          validate={validateAddress}
          placeholder="noc@example.com"
          mono
        />
        {result && (
          <NoticeBanner intent={result.ok ? 'success' : 'danger'}>
            <span className="break-words">{result.message}</span>
          </NoticeBanner>
        )}
      </div>
    </Dialog>
  )
}
