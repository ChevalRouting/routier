import { DiffView, withContext, type ViewLine } from '@/components/DiffView'
import { ApplyDialogProps } from '@/components/macros/shared'
import { api } from '@/lib/client'
import { Button, Dialog, EmptyState, NoticeBanner, Spinner } from 'cheval-ui'
import { CheckCircle2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'

export function ApplyDialog({ macro, onClose, onApplied }: ApplyDialogProps) {
  const [diffLines, setDiffLines] = useState<ViewLine[] | null>(null)
  const [diffError, setDiffError] = useState<string | null>(null)
  const [applying, setApplying] = useState(false)
  const [loadingDiff, setLoadingDiff] = useState(true)

  useEffect(() => {
    api.apiMacrosIdDiffGet({ id: macro.id })
      .then((raw = []) => {
        setLoadingDiff(false)
        if (!raw.length || raw.every((l) => l.type === 'same')) {
          setDiffLines([])
        } else {
          setDiffLines(withContext(raw))
        }
      })
      .catch((err: unknown) => {
        setLoadingDiff(false)
        setDiffError((err as Error).message || 'Failed to load diff')
      })
  }, [macro.id])

  const doApply = async () => {
    setApplying(true)
    try {
      const result = await api.apiMacrosIdApplyPost({ id: macro.id, TypesMacroApplyRequest: { force: true } })
      if (result.warning) {
        toast.warning(`Applied with warning: ${result.warning}`)
      } else {
        toast.success(`Macro "${macro.name}" applied`)
      }
      onApplied()
      onClose()
    } catch (err: unknown) {
      toast.error((err as Error).message || 'Failed to apply macro')
      setApplying(false)
    }
  }

  return (
    <Dialog
      open
      onClose={onClose}
      title={`Apply "${macro.name}"`}
      description={macro.description || `Sections: ${(macro.sections ?? []).join(', ')}`}
      size="xl"
      footer={
        <>
          <Button onClick={onClose} disabled={applying}>
            Cancel
          </Button>
          <Button
            variant="suggested"
            onClick={doApply}
            disabled={!!diffError}
            busy={applying}
          >
            Apply
          </Button>
        </>
      }
    >
      {diffError && (
        <NoticeBanner intent="danger">{diffError}</NoticeBanner>
      )}

      {!diffError && loadingDiff && (
        <Spinner />
      )}

      {!diffError && !loadingDiff && diffLines !== null && (
        diffLines.length === 0
          ? (
            <EmptyState icon={<CheckCircle2 />} title="No Changes" />
          )
          : (
            <div className="overflow-auto rounded-[var(--radius-control)] bg-muted/30 p-3">
              <DiffView lines={diffLines} />
            </div>
          )
      )}
    </Dialog>
  )
}
