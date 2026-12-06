import type { TypesSnapshotInfo } from '@/api'
import { api } from '@/lib/client'
import { ComboRow, Dialog, EmptyState, NoticeBanner, PreferencesGroup, Select, SelectContent, SelectItem, SelectTrigger, SelectValue, Spinner } from 'cheval-ui'
import { FileText } from 'lucide-react'
import { useEffect, useState } from 'react'
import { CodeBlock } from '@/components/ui/CodeBlock'

interface SnapshotBrowserProps {
  snapshot: TypesSnapshotInfo
  onClose: () => void
}

interface ArtifactState {
  content: string | null
  error: string | null
}

export function SnapshotBrowser({ snapshot, onClose }: SnapshotBrowserProps) {
  const files = snapshot.files ?? []
  const [dest, setDest] = useState(files[0] ?? '')
  const [state, setState] = useState<ArtifactState>({ content: null, error: null })

  useEffect(() => {
    if (!dest) return
    let active = true
    setState({ content: null, error: null })
    api.apiSnapshotsIdArtifactGet({ id: snapshot.id, dest })
      .then((artifact) => { if (active) setState({ content: artifact.content, error: null }) })
      .catch((error: unknown) => { if (active) setState({ content: null, error: (error as Error).message }) })
    return () => { active = false }
  }, [snapshot.id, dest])

  return (
    <Dialog
      open
      onClose={onClose}
      title="Snapshot Artifacts"
      description={`Files saved before apply ${snapshot.id}, ${new Date(snapshot.time).toLocaleString()}`}
      size="xl"
    >
      <div className="space-y-4">
        {files.length === 0 ? <EmptyState icon={<FileText />} title="No Saved Artifacts" /> : (
          <>
            <PreferencesGroup>
              <ComboRow title="Artifact">
                <Select value={dest} onValueChange={setDest}>
                  <SelectTrigger className="font-mono"><SelectValue /></SelectTrigger>
                  <SelectContent>{files.map((file) => <SelectItem key={file} value={file} className="font-mono">{file}</SelectItem>)}</SelectContent>
                </Select>
              </ComboRow>
            </PreferencesGroup>
            {state.error ? <NoticeBanner intent="danger">{state.error}</NoticeBanner>
              : state.content === null ? <Spinner />
                : state.content === '' ? <EmptyState title="No Saved Content" message="This file may not have existed before the apply" />
                  : <CodeBlock className="max-h-[60vh]">{state.content}</CodeBlock>}
          </>
        )}
      </div>
    </Dialog>
  )
}
