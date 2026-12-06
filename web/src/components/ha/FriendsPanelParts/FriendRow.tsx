import type { TypesFriendInfo as FriendInfo, TypesFriendStatus as FriendStatus } from '@/api'
import { EditFriendSheet } from '@/components/ha/FriendsPanel'
import { api } from '@/lib/client'
import { AlertDialog, Badge, MenuButton, type MenuSections, StatusChip, TableCell, TableRow } from 'cheval-ui'
import { Ellipsis, Pencil, Send, ShieldAlert, ShieldCheck, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

type FriendRowShape = {
  info: FriendInfo; status?: FriendStatus; onOpen: () => void; onChanged: () => void
}

function reachability(status?: FriendStatus) {
  if (!status) return <StatusChip intent="neutral" label="Unknown" />
  if (status.reachable) return <StatusChip intent="success" label={status.rtt_ms ? `Reachable · ${status.rtt_ms}ms` : 'Reachable'} />
  return <StatusChip intent="danger" label="Unreachable" />
}

export function FriendRow({ info, status, onOpen, onChanged }: FriendRowShape) {
  const [confirmRemove, setConfirmRemove] = useState(false)
  const [confirmDelete, setConfirmDelete] = useState<string[] | null>(null)
  const [editOpen, setEditOpen] = useState(false)
  const [busy, setBusy] = useState(false)

  const doSync = async () => {
    setBusy(true)
    try {
      const res = await api.apiFriendsNameSyncPost({ name: info.name })
      const failed = res.filter((r) => r.error)
      if (failed.length) failed.forEach((r) => toast.error(`${r.name}: ${r.error}`))
      else toast.success(`Synced ${info.name}`)
    } catch (err) {
      toast.error((err as Error).message)
    } finally { setBusy(false); onChanged() }
  }

  const doPair = async () => {
    setBusy(true)
    try {
      await api.apiFriendsNamePairPost({ name: info.name, TypesVerifyFriendRequest: { fingerprint: info.fingerprint } })
      toast.success(`Paired with ${info.name}: encryption established`)
      onChanged()
    } catch (err) {
      toast.error((err as Error).message)
    } finally { setBusy(false) }
  }

  const startDelete = async () => {
    setBusy(true)
    try {
      const res = await api.apiFriendsNameDelete({ name: info.name })
      setConfirmRemove(false)
      if (res.deleted) { toast.success(`Removed ${info.name}`); onChanged() }
      else setConfirmDelete((res.sections ?? []).map((s) => `${s.section} ${s.key}`))
    } catch (err) {
      setConfirmRemove(false)
      toast.error((err as Error).message)
      onChanged()
    } finally { setBusy(false) }
  }

  const confirmDeleteNow = async () => {
    setBusy(true)
    try {
      await api.apiFriendsNameDelete({ name: info.name, confirm: true })
      toast.success(`Removed ${info.name}`)
      setConfirmDelete(null)
      onChanged()
    } catch (err) {
      toast.error((err as Error).message)
      setConfirmDelete(null)
      onChanged()
    } finally { setBusy(false) }
  }

  const menu: MenuSections = [
    [
      ...(info.ha ? [{ key: 'sync', label: 'Sync', icon: Send, disabled: busy, onSelect: () => { void doSync() } }] : []),
      ...(!info.paired ? [{ key: 'pair', label: 'Verify & Pair', icon: ShieldCheck, disabled: busy, onSelect: () => { void doPair() } }] : []),
      { key: 'edit', label: 'Edit…', icon: Pencil, onSelect: () => setEditOpen(true) },
    ],
    [{ key: 'remove', label: 'Remove…', icon: Trash2, destructive: true, disabled: busy, onSelect: () => setConfirmRemove(true) }],
  ]

  return (
    <TableRow openLabel={info.name} onClick={onOpen} rowMenu={menu}>
      <TableCell data-title>
        <div className="font-medium">{info.name}</div>
        {info.hostname && info.hostname !== info.name && <div className="font-mono text-xs text-muted-foreground">{info.hostname}</div>}
      </TableCell>
      <TableCell>
        <div className="space-y-1">
          {reachability(status)}
          {status && !status.reachable && status.last_error && <div className="text-xs text-muted-foreground break-all">{status.last_error}</div>}
          {status && !status.identity_match && <div className="flex items-center gap-1 text-xs text-danger"><ShieldAlert className="h-3 w-3" />identity mismatch</div>}
          {status?.reachable && !status.encryption && <div className="flex items-center gap-1 text-xs text-warning"><ShieldAlert className="h-3 w-3" />no encryption</div>}
        </div>
      </TableCell>
      <TableCell>
        <div className="flex flex-wrap gap-1">
          {info.ha && <Badge variant="info">HA</Badge>}
          {info.paired ? <Badge variant="neutral">paired</Badge> : <Badge variant="warning">unverified</Badge>}
          {status?.identity_match && <Badge variant="success">verified</Badge>}
          {!info.enabled && <Badge variant="neutral">disabled</Badge>}
          {status?.conntrackd_running && <Badge variant="neutral">conntrackd</Badge>}
        </div>
      </TableCell>
      <TableCell className="text-xs text-muted-foreground">{status?.version ? `v${status.version}` : '-'}</TableCell>
      <TableCell>
        <div className="flex flex-wrap gap-1">
          {(status?.vrrp ?? []).map((v) => <Badge key={v.instance} variant="neutral" className="font-mono">{v.instance}: {v.state}</Badge>)}
        </div>
      </TableCell>
      <TableCell className="font-mono text-xs text-muted-foreground break-all">
        <div>{info.url}</div>
        {info.fingerprint && <div className="mt-0.5 break-all">{info.fingerprint}</div>}
      </TableCell>
      <TableCell data-wide className="text-right">
        <MenuButton label={`Actions for ${info.name}`} sections={menu} align="end">
          <Ellipsis className="h-4 w-4" />
        </MenuButton>
        {editOpen && <EditFriendSheet info={info} onClose={() => setEditOpen(false)} onSaved={onChanged} />}
        <AlertDialog
          open={confirmRemove}
          onCancel={() => setConfirmRemove(false)}
          onConfirm={() => { void startDelete() }}
          title={`Remove ${info.name}?`}
          description="The friend is removed immediately"
          confirmLabel="Remove"
          destructive
          busy={busy}
        />
        <AlertDialog
          open={confirmDelete !== null}
          onCancel={() => setConfirmDelete(null)}
          onConfirm={() => { void confirmDeleteNow() }}
          title={`Remove ${info.name}?`}
          description="Config sections derived from this friend are also removed"
          confirmLabel="Remove All"
          destructive
          busy={busy}
        >
          <ul className="space-y-1.5 text-left font-mono text-sm">
            {(confirmDelete ?? []).map((s) => <li key={s}>· {s}</li>)}
          </ul>
        </AlertDialog>
      </TableCell>
    </TableRow>
  )
}
