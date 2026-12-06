import type { TypesDiffLine as DiffLine, TypesFileDiff as FileDiff } from '@/api'
import { api } from '@/lib/client'
import { Button, Dialog, DiffCard, EmptyState, NoticeBanner, Spinner } from 'cheval-ui'
import { CheckCircle2 } from 'lucide-react'
import { useEffect, useState } from 'react'

interface DiffModalProps {
  onApply: () => void
  onClose: () => void
  applying: boolean
  applyBlocked?: boolean
}

export default function DiffModal({ onApply, onClose, applying, applyBlocked = false }: DiffModalProps) {
  const [configLines, setConfigLines] = useState<DiffLine[] | null>(null)
  const [files, setFiles] = useState<FileDiff[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    Promise.all([api.apiConfigDiffGet(), api.apiConfigRenderDiffGet()])
      .then(([cfg, rendered]) => {
        setConfigLines(cfg ?? [])
        setFiles(rendered ?? [])
      })
      .catch((err: unknown) => setError((err as Error).message || 'Failed to load diff'))
  }, [])

  const configChanged = !!configLines && configLines.some((l) => l.type !== 'same')
  const loaded = configLines !== null && files !== null
  const noChanges = loaded && !configChanged && files!.length === 0

  return (
    <Dialog
      open
      onClose={onClose}
      title="Pending Changes"
      size="xl"
      footer={
        <>
          <Button onClick={onClose} disabled={applying}>
            Cancel
          </Button>
          <Button variant="suggested" onClick={onApply} disabled={applyBlocked || !loaded || noChanges || !!error} busy={applying}>
            Apply
          </Button>
        </>
      }
    >
      {error && <NoticeBanner intent="danger">{error}</NoticeBanner>}

      {!error && !loaded && <Spinner />}

      {noChanges && <EmptyState icon={<CheckCircle2 />} title="No Changes" />}

      {loaded && !noChanges && (
        <div className="space-y-2">
          {configChanged && configLines && (
            <DiffCard file="config.yml" status="modified" lines={configLines} defaultOpen />
          )}
          {files?.map((f) => (
            <DiffCard key={f.file} file={f.file} status={f.status} lines={f.lines ?? []} />
          ))}
        </div>
      )}
    </Dialog>
  )
}
