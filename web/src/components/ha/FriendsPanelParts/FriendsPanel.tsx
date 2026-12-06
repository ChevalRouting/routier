import type { TypesFriendInfo as FriendInfo, TypesFriendStatus as FriendStatus } from '@/api'
import { FriendDetailView } from '@/components/ha/FriendDetailView'
import { AddFriendSheet, FriendRow } from '@/components/ha/FriendsPanel'
import { api } from '@/lib/client'
import { useFetch } from '@/lib/useFetch'
import { Button, EmptyState, PageHeader, ReloadButton, Spinner, Table, TableBody, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { Handshake, Plus, Send } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { toast } from 'sonner'

export function FriendsPanel() {
  const { data: friends, isLoading, reload } = useFetch<FriendInfo[]>(() => api.apiFriendsGet())
  const { data: statuses, reload: reloadStatus } = useFetch<FriendStatus[]>(() => api.apiFriendsStatusGet())
  const [adding, setAdding] = useState(false)
  const [syncing, setSyncing] = useState(false)
  const [params, setParams] = useSearchParams()
  const selected = params.get('friend')

  useEffect(() => {
    const tick = () => { reloadStatus() }
    const id = setInterval(tick, 10000)
    return () => clearInterval(id)
  }, [reloadStatus])

  const viewed = useRef(selected)
  useEffect(() => {
    if (viewed.current && !selected) {
      reload()
      reloadStatus()
    }
    viewed.current = selected
  }, [selected, reload, reloadStatus])

  const statusByName = new Map((statuses ?? []).map((s) => [s.name, s]))
  const reloadAll = () => { reload(); reloadStatus() }

  const syncAll = async () => {
    setSyncing(true)
    try {
      const res = await api.apiFriendsSyncPost()
      const failed = res.filter((r) => r.error)
      if (failed.length) failed.forEach((r) => toast.error(`${r.name}: ${r.error}`))
      else toast.success('HA cluster synced')
    } catch (err) {
      toast.error((err as Error).message)
    } finally { setSyncing(false); reloadAll() }
  }

  const open = (name: string) => setParams({ friend: name })


  if (selected) {
    return <FriendDetailView name={selected} />
  }

  if (isLoading) return <Spinner />

  const list = friends ?? []
  const hasHA = list.some((f) => f.ha)

  return (
    <div className="space-y-6">
      <PageHeader
        title="Friends"
        compactAction={
          <>
            <ReloadButton onClick={reloadAll} />
            {hasHA && <Button variant="ghost" size="icon" onClick={syncAll} busy={syncing} aria-label="Sync HA" title="Sync HA">{!syncing && <Send className="h-4 w-4" />}</Button>}
            {list.length > 0 && <Button variant="ghost" size="icon" onClick={() => setAdding(true)} aria-label="Add Friend…" title="Add Friend…"><Plus className="h-4 w-4" /></Button>}
          </>
        }
        action={
          <div className="flex items-center gap-2">
            <ReloadButton onClick={reloadAll} />
            {hasHA && (
              <Button variant="outline" className="gap-1.5" onClick={syncAll} busy={syncing}>
                {!syncing && <Send className="h-3.5 w-3.5" />}Sync HA
              </Button>
            )}
            {list.length > 0 && (
              <Button variant="suggested" onClick={() => setAdding(true)}>Add Friend…</Button>
            )}
          </div>
        }
      />

      {list.length === 0 ? (
        <EmptyState icon={<Handshake />} title="No Friends"
          action={<Button variant="suggested" onClick={() => setAdding(true)}>Add Friend…</Button>} />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>Name</TableHead>
              <TableHead>Status</TableHead>
              <TableHead priority={2}>Tags</TableHead>
              <TableHead priority={2}>Version</TableHead>
              <TableHead priority={3}>VRRP</TableHead>
              <TableHead priority={3}>URL</TableHead>
              <TableHead className="w-10"><span className="sr-only">Actions</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.map((f) => (
              <FriendRow key={f.name} info={f} status={statusByName.get(f.name)} onOpen={() => open(f.name)} onChanged={reloadAll} />
            ))}
          </TableBody>
        </Table>
      )}

      {adding && <AddFriendSheet onClose={() => setAdding(false)} onAdded={reloadAll} />}
    </div>
  )
}
