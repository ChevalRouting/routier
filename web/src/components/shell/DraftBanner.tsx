import { AlertDialog, Button, NoticeBanner } from 'cheval-ui'
import { useState } from 'react'
import type { ApplyFailure } from '@/lib/applyFailure'

interface DraftBannerProps {
  editing: boolean
  savingDraft: boolean
  saveDisabled: boolean
  staging: boolean
  applying: boolean
  applyBlocked: boolean
  applyFailure: ApplyFailure | null
  canSaveMacro: boolean
  onSaveDraft: () => void
  onDiscardEdits: () => void
  onDiscardDraft: () => Promise<void>
  onApply: () => void
  onSaveMacro: () => void
  onShowLogs: () => void
}

function bannerTitle({ editing, staging, applyFailure }: DraftBannerProps): string {
  if (editing) return 'Unsaved edits'
  if (applyFailure) return 'Apply failed'
  if (staging) return 'Draft not applied'
  return ''
}

export function DraftBanner(props: DraftBannerProps) {
  const { editing, savingDraft, saveDisabled, staging, applying, applyFailure, canSaveMacro } = props
  const [confirmDiscard, setConfirmDiscard] = useState(false)
  const [discarding, setDiscarding] = useState(false)

  if (!editing && !staging && !applyFailure) return null

  const discardDraft = async () => {
    setDiscarding(true)
    try {
      await props.onDiscardDraft()
      setConfirmDiscard(false)
    } finally {
      setDiscarding(false)
    }
  }

  const failed = !editing && !!applyFailure

  const actions = editing ? (
    <>
      <Button onClick={props.onDiscardEdits} disabled={savingDraft || applying}>Discard Edits</Button>
      <Button variant="suggested" onClick={props.onSaveDraft} disabled={applying || saveDisabled} busy={savingDraft}>Save Draft</Button>
    </>
  ) : (
    <>
      {failed && <Button onClick={props.onShowLogs}>Check Logs</Button>}
      {staging && <Button onClick={() => setConfirmDiscard(true)} disabled={applying}>Discard Draft…</Button>}
      {staging && canSaveMacro && (
        <Button className="hidden sm:inline-flex" onClick={props.onSaveMacro} disabled={applying}>Save as Macro…</Button>
      )}
      <Button variant="suggested" onClick={props.onApply} disabled={props.applyBlocked} busy={applying}>
        {failed ? 'Retry Apply…' : 'Apply…'}
      </Button>
    </>
  )

  return (
    <>
      <NoticeBanner intent={failed ? 'danger' : 'warning'} title={bannerTitle(props)} actions={actions}>
        {failed ? applyFailure.message : undefined}
      </NoticeBanner>
      <AlertDialog
        open={confirmDiscard}
        onCancel={() => setConfirmDiscard(false)}
        onConfirm={discardDraft}
        title="Discard Draft?"
        description="All saved changes that are not applied are lost"
        confirmLabel="Discard Draft"
        destructive
        busy={discarding}
      />
    </>
  )
}
