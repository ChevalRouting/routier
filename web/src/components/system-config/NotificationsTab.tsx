import type { ConfigAlertsConfig as AlertsConfig, ConfigMailConfig as MailConfig, ConfigNotificationsConfig as NotificationsConfig } from '@/api'
import { validateAddress } from '@/components/reports/recipients'
import { TestMailDialog } from '@/components/reports/TestMailDialog'
import { OnStateChange } from '@/components/system-config/shared'
import { api } from '@/lib/client'
import { useDataRefresh } from '@/lib/dataVersion'
import { useFetch } from '@/lib/useFetch'
import { usePageSave } from '@/lib/usePageSave'
import { Button, ComboRow, EmptyState, EntryRow, IntegerEntryRow, PreferencesGroup, Row, Segmented, Spinner, SwitchRow, TagInput } from 'cheval-ui'
import { CircleAlert, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'

type NotificationsTabShape = { onStateChange: OnStateChange }

type Security = 'starttls' | 'tls' | 'none'

type SecurityOption = { value: Security; label: string }

type MailDraft = Omit<MailConfig, 'password'>

const SECURITY_OPTIONS: SecurityOption[] = [
  { value: 'starttls', label: 'STARTTLS' },
  { value: 'tls', label: 'TLS' },
  { value: 'none', label: 'None' },
]

const EMPTY_MAIL: MailDraft = { host: '', from: '' }

function defaultPort(security: string | undefined): string {
  return security === 'tls' ? '465' : '587'
}

function mailDraft(mail: MailConfig | undefined): MailDraft {
  if (!mail) return EMPTY_MAIL
  const { password: _password, ...rest } = mail
  return rest
}

function mailIsEmpty(mail: MailDraft, password: string): boolean {
  return !mail.host && !mail.from && !mail.username && !password && !mail.name && !mail.port && (mail.recipients ?? []).length === 0
}

function validateURL(value: string): string | null {
  if (!value) return null
  try {
    const url = new URL(value)
    return (url.protocol === 'http:' || url.protocol === 'https:') && url.host ? null : 'Enter an http or https URL'
  } catch {
    return 'Enter an http or https URL'
  }
}

export function NotificationsTab({ onStateChange }: NotificationsTabShape) {
  const { data, isLoading, error, reload } = useFetch<NotificationsConfig | null>(() => api.apiConfigSectionGet({ section: 'notifications' }) as Promise<NotificationsConfig | null>)
  const [mail, setMail] = useState<MailDraft>(EMPTY_MAIL)
  const [savedPassword, setSavedPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [baseURL, setBaseURL] = useState('')
  const [alerts, setAlerts] = useState<AlertsConfig>({})
  const [initialized, setInitialized] = useState(false)
  const [testOpen, setTestOpen] = useState(false)
  const { isDirty, markDirty, save, saving } = usePageSave('notifications')
  useDataRefresh(() => setInitialized(false))

  useEffect(() => {
    if (isLoading || initialized || error) return
    setMail(mailDraft(data?.mail))
    setSavedPassword(data?.mail?.password ?? '')
    setNewPassword('')
    setBaseURL(data?.base_url ?? '')
    setAlerts(data?.alerts ?? {})
    setInitialized(true)
  }, [data, isLoading, initialized, error])

  const password = newPassword || savedPassword
  const mailEnabled = !!mail.host.trim() && !!mail.from.trim()

  const buildConfig = useCallback((): NotificationsConfig => {
    const outgoing = mailIsEmpty(mail, password) ? undefined : { ...mail, host: mail.host.trim(), from: mail.from.trim(), password: password || undefined }
    const activeAlerts = alerts.bgp || alerts.rollback ? alerts : undefined
    return { mail: outgoing, base_url: baseURL.trim() || undefined, alerts: activeAlerts }
  }, [mail, password, baseURL, alerts])

  const handleSave = useCallback(() => save(buildConfig()), [save, buildConfig])
  useEffect(() => { onStateChange({ isDirty, saving, save: handleSave }) }, [isDirty, saving, handleSave, onStateChange])

  const patchMail = (next: Partial<MailDraft>) => { setMail((prev) => ({ ...prev, ...next })); markDirty() }
  const patchAlerts = (next: Partial<AlertsConfig>) => { setAlerts((prev) => ({ ...prev, ...next })); markDirty() }
  const typePassword = (value: string) => { setNewPassword(value); markDirty() }
  const removePassword = () => { setSavedPassword(''); setNewPassword(''); markDirty() }
  const editBaseURL = (value: string) => { setBaseURL(value); markDirty() }

  if (isLoading) return <Spinner />
  if (error) return <EmptyState icon={<CircleAlert />} title="Notifications Unavailable" message={error} action={<Button variant="outline" onClick={() => { void reload(true) }}>Retry</Button>} />

  const fromError = mail.from && validateAddress(mail.from) ? 'Enter an email address' : null
  const hostMissing = !mail.host.trim() && !mailIsEmpty(mail, password) ? 'Required to send mail' : null
  const fromMissing = !mail.from.trim() && !mailIsEmpty(mail, password) ? 'Required to send mail' : null

  return (
    <div className="space-y-6">
      <PreferencesGroup title="Outgoing Mail">
        <EntryRow title="SMTP Server" value={mail.host} onChange={(e) => patchMail({ host: e.target.value })} placeholder="smtp.example.com" error={hostMissing} className="font-mono" />
        <ComboRow title="Security">
          <Segmented label="Security" value={(mail.security || 'starttls') as Security} onChange={(v) => patchMail({ security: v })} options={SECURITY_OPTIONS} />
        </ComboRow>
        <IntegerEntryRow title="Port" optional min={1} max={65535} value={mail.port ?? null} onValueChange={(v) => patchMail({ port: v ?? undefined })} placeholder={defaultPort(mail.security)} className="font-mono" />
        <EntryRow title="Username" value={mail.username ?? ''} onChange={(e) => patchMail({ username: e.target.value || undefined })} placeholder="Optional" autoComplete="off" className="font-mono" />
        <EntryRow
          title="Password"
          type="password"
          autoComplete="new-password"
          value={newPassword}
          onChange={(e) => typePassword(e.target.value)}
          placeholder={savedPassword ? 'Saved, type to replace' : 'Optional'}
          suffix={savedPassword ? (
            <Button variant="ghost" size="icon" onClick={removePassword} aria-label="Remove Saved Password" title="Remove Saved Password" className="text-muted-foreground hover:text-destructive">
              <Trash2 className="h-4 w-4" />
            </Button>
          ) : undefined}
        />
        <EntryRow title="Sender Address" value={mail.from} onChange={(e) => patchMail({ from: e.target.value })} placeholder="router@example.com" error={fromError ?? fromMissing} className="font-mono" />
        <EntryRow title="Sender Name" value={mail.name ?? ''} onChange={(e) => patchMail({ name: e.target.value || undefined })} placeholder="Hostname" />
      </PreferencesGroup>

      <PreferencesGroup>
        <TagInput title="Recipients" label="Recipients" help="Receive reports and alerts" values={mail.recipients ?? []} onChange={(v) => patchMail({ recipients: v.length > 0 ? v : undefined })} validate={validateAddress} placeholder="noc@example.com" mono />
      </PreferencesGroup>

      <PreferencesGroup>
        <EntryRow title="Base URL" help="Links in mails; empty derives it from the hostname and web TLS settings" value={baseURL} onChange={(e) => editBaseURL(e.target.value)} placeholder="https://router.example.com:8080" error={validateURL(baseURL.trim())} className="font-mono" />
      </PreferencesGroup>

      <PreferencesGroup title="Alerts" description={mailEnabled ? undefined : 'Needs an SMTP server and a sender address'}>
        <SwitchRow title="BGP Sessions" subtitle="Mail when a session stays down over 5 minutes, and when it recovers" checked={!!alerts.bgp} disabled={!mailEnabled && !alerts.bgp} onCheckedChange={(v) => patchAlerts({ bgp: v })} />
        <SwitchRow title="Rollbacks" subtitle="Mail when an apply is rolled back" checked={!!alerts.rollback} disabled={!mailEnabled && !alerts.rollback} onCheckedChange={(v) => patchAlerts({ rollback: v })} />
      </PreferencesGroup>

      <PreferencesGroup description="Uses the applied configuration, so apply changes first">
        <Row title="Test Mail">
          <Button variant="outline" onClick={() => setTestOpen(true)}>Send Test Mail…</Button>
        </Row>
      </PreferencesGroup>

      <TestMailDialog open={testOpen} onClose={() => setTestOpen(false)} recipients={mail.recipients ?? []} />
    </div>
  )
}
