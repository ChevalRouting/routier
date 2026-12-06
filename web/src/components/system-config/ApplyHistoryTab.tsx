import { resultBadge } from '@/components/system-config/shared'
import { api } from '@/lib/client'
import { useFetch } from '@/lib/useFetch'
import { Badge, Button, Dialog, EmptyState, MenuButton, type MenuSections, NoticeBanner, Pagination, ReloadButton, Spinner, Table, TableBody, TableCell, TableHead, TableHeader, TableRow, usePagination } from 'cheval-ui'
import { Ellipsis, FileText, FolderOpen, History } from 'lucide-react'
import { useEffect, useState } from 'react'
import { CodeBlock } from '@/components/ui/CodeBlock'
import type { TypesSnapshotInfo } from '@/api'
import { SnapshotBrowser } from './SnapshotBrowser'

type ApplyHistoryTabShape = { onActionChange: (a: React.ReactNode) => void }

export function ApplyHistoryTab({ onActionChange }: ApplyHistoryTabShape) {
  const { data, isLoading, reload } = useFetch(() => api.apiApplyLogsGet())
  const { data: snapshotData, error: snapshotError } = useFetch(() => api.apiSnapshotsGet())
  const [openId, setOpenId] = useState<string | null>(null)
  const [logText, setLogText] = useState('')
  const [browsing, setBrowsing] = useState<TypesSnapshotInfo | null>(null)

  const snapshots = new Map((snapshotData?.snapshots ?? []).map((snapshot) => [snapshot.id, snapshot]))
  const openRecord = data?.records?.find((record) => record.id === openId)
  const linkedSnapshot = openRecord?.snap_id ? snapshots.get(openRecord.snap_id) : undefined

  const browseSnapshot = (snapshot: TypesSnapshotInfo) => {
    setOpenId(null)
    setBrowsing(snapshot)
  }

  const browseLinkedSnapshot = (id: string | undefined) => {
    const snapshot = id ? snapshots.get(id) : undefined
    if (snapshot) browseSnapshot(snapshot)
  }

  const view = (id: string) => setOpenId(id)

  useEffect(() => {
    if (!openId) return
    let active = true
    setLogText('Loading…')
    api.apiApplyLogsIdGet({ id: openId })
      .then((text) => { if (active) setLogText(text) })
      .catch(() => { if (active) setLogText('Failed to load log.') })
    return () => { active = false }
  }, [openId])

  useEffect(() => {
    onActionChange(<ReloadButton onClick={() => reload()} />)
    return () => onActionChange(null)
  }, [reload, onActionChange])

  const recordMenu = (id: string, snapId: string | undefined): MenuSections => [
    [
      { key: 'log', label: 'View Log', icon: FileText, onSelect: () => view(id) },
      ...(snapId && snapshots.has(snapId) ? [{ key: 'snapshot', label: 'Browse Snapshot', icon: FolderOpen, onSelect: () => browseLinkedSnapshot(snapId) }] : []),
    ],
  ]

  const records = data?.records ?? []
  const { page, setPage, totalPages, pageItems, total, pageSize } = usePagination(records, 15)
  if (isLoading) return <Spinner />

  return (
    <div className="space-y-3">
      {snapshotError && <NoticeBanner intent="danger">Could not check linked snapshots: {snapshotError}</NoticeBanner>}
      {records.length === 0 ? (
        <EmptyState
          icon={<History />}
          title="No Applies"
        />
      ) : (
        <>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Started</TableHead><TableHead priority={3}>Source</TableHead>
              <TableHead>Status</TableHead><TableHead priority={2}>Snapshot</TableHead><TableHead className="w-10"><span className="sr-only">Actions</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {pageItems.map((r) => {
              const menu = recordMenu(r.id, r.snap_id)
              return (
                <TableRow key={r.id} openLabel={new Date(r.started_at).toLocaleString()} onClick={() => view(r.id)} rowMenu={menu}>
                  <TableCell data-title className="font-mono text-xs">{new Date(r.started_at).toLocaleString()}</TableCell>
                  <TableCell><Badge variant="neutral">{r.source}</Badge></TableCell>
                  <TableCell>{resultBadge(r)}</TableCell>
                  <TableCell className="font-mono text-xs text-muted-foreground">
                    {r.snap_id ? <span>{r.snap_id}{snapshotData && !snapshots.has(r.snap_id) ? ' (unavailable)' : ''}</span> : '-'}
                  </TableCell>
                  <TableCell data-wide className="text-right">
                    <MenuButton label={`Actions for ${r.id}`} sections={menu} align="end">
                      <Ellipsis className="h-4 w-4" />
                    </MenuButton>
                  </TableCell>
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
        <Pagination page={page} totalPages={totalPages} total={total} pageSize={pageSize} onPage={setPage} unit="applies" />
        </>
      )}

      {browsing && <SnapshotBrowser key={browsing.id} snapshot={browsing} onClose={() => setBrowsing(null)} />}

      <Dialog open={!!openId} onClose={() => setOpenId(null)} title={`Apply Log · ${openId ?? ''}`} size="lg" footer={linkedSnapshot && <Button variant="outline" onClick={() => browseSnapshot(linkedSnapshot)}>Browse Snapshot</Button>}>
        <CodeBlock className="max-h-[60vh]">{logText}</CodeBlock>
      </Dialog>
    </div>
  )
}
