import type { TypesSnapshotInfo as SnapshotInfo } from '@/api'
import { api } from '@/lib/client'
import { useFetch } from '@/lib/useFetch'
import { AlertDialog, EmptyState, MenuButton, type MenuSections, NoticeBanner, Pagination, Spinner, Table, TableBody, TableCell, TableHead, TableHeader, TableRow, usePagination } from 'cheval-ui'
import { Ellipsis, FolderOpen, RotateCcw } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { SnapshotBrowser } from './SnapshotBrowser'

type SnapshotsTabShape = { onChanged: () => void }

export function SnapshotsTab({ onChanged }: SnapshotsTabShape) {
  const { data, isLoading, error, reload } = useFetch(() => api.apiSnapshotsGet())
  const [busy, setBusy] = useState<string | null>(null)
  const [confirm, setConfirm] = useState<SnapshotInfo | null>(null)
  const [browsing, setBrowsing] = useState<SnapshotInfo | null>(null)

  const restore = (s: SnapshotInfo) => setConfirm(s)

  const doRestore = () => {
    const s = confirm
    if (!s) return
    setConfirm(null)
    setBusy(s.id)
    api.apiSnapshotsIdRestorePost({ id: s.id })
      .then(() => { toast.success('Snapshot restored'); reload(); onChanged() })
      .catch((e) => toast.error(`Restore failed: ${e.message}`))
      .finally(() => setBusy(null))
  }

  const snapshotMenu = (s: SnapshotInfo): MenuSections => [
    [{ key: 'browse', label: 'Browse', icon: FolderOpen, onSelect: () => setBrowsing(s) }],
    [{ key: 'restore', label: 'Restore…', icon: RotateCcw, destructive: true, disabled: busy === s.id, onSelect: () => restore(s) }],
  ]

  const snapshots = data?.snapshots ?? []
  const { page, setPage, totalPages, pageItems, total, pageSize } = usePagination(snapshots, 15)
  if (isLoading) return <Spinner />

  return (
    <div className="space-y-3">
      {error && <NoticeBanner intent="danger">Could not load snapshots: {error}</NoticeBanner>}
      {snapshots.length === 0 ? (
        <EmptyState
          icon={<RotateCcw />}
          title="No Snapshots"
        />
      ) : (
        <>
        <Table>
          <TableHeader>
            <TableRow><TableHead>Time</TableHead><TableHead priority={2}>ID</TableHead><TableHead priority={3}>Files</TableHead><TableHead className="w-10"><span className="sr-only">Actions</span></TableHead></TableRow>
          </TableHeader>
          <TableBody>
            {pageItems.map((s) => {
              const menu = snapshotMenu(s)
              return (
              <TableRow key={s.id} openLabel={new Date(s.time).toLocaleString()} onClick={() => setBrowsing(s)} rowMenu={menu}>
                <TableCell data-title className="font-mono text-xs">{new Date(s.time).toLocaleString()}</TableCell>
                <TableCell className="font-mono text-xs text-muted-foreground">{s.id}</TableCell>
                <TableCell>{(s.files ?? []).length}</TableCell>
                <TableCell data-wide className="text-right">
                  <MenuButton label={`Actions for ${s.id}`} sections={menu} align="end">
                    <Ellipsis className="h-4 w-4" />
                  </MenuButton>
                </TableCell>
              </TableRow>
              )
            })}
          </TableBody>
        </Table>
        <Pagination page={page} totalPages={totalPages} total={total} pageSize={pageSize} onPage={setPage} unit="snapshots" />
        </>
      )}

      {browsing && <SnapshotBrowser key={browsing.id} snapshot={browsing} onClose={() => setBrowsing(null)} />}

      <AlertDialog
        open={!!confirm}
        onCancel={() => setConfirm(null)}
        onConfirm={doRestore}
        title="Restore Snapshot?"
        description={confirm ? `Reverts the managed files to their state before apply ${confirm.id}. The current files will be overwritten.` : undefined}
        confirmLabel="Restore"
        cancelLabel="Cancel"
        destructive
      />
    </div>
  )
}
