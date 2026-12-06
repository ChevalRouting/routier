import type { TypesAnnouncement as Announcement, TypesAnnouncementLevelEnum as AnnouncementLevel } from '@/api'
import { api } from '@/lib/client'
import { useFetch } from '@/lib/useFetch'
import { AlertDialog, Badge, Button, ChoiceRow, EmptyState, MenuButton, PageHeader, PreferencesGroup, Sheet, Spinner, SwitchRow, Table, TableBody, TableCell, TableHead, TableHeader, TableRow, TextAreaRow, type MenuSections } from 'cheval-ui'
import { Ellipsis, Megaphone, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

type AnnouncementSheetShape = {
  initial?: Announcement
  submitLabel: string
  onSubmit: (input: AnnouncementInput) => Promise<boolean>
  onClose: () => void
}

const LEVELS: AnnouncementLevel[] = ['info', 'warning', 'danger']

type AnnouncementInput = Pick<Announcement, 'message' | 'level' | 'enabled' | 'dismissible'>

function AnnouncementSheet({ initial, submitLabel, onSubmit, onClose }: AnnouncementSheetShape) {
  const [message, setMessage] = useState(initial?.message ?? '')
  const [level, setLevel] = useState<AnnouncementLevel>(initial?.level ?? 'info')
  const [enabled, setEnabled] = useState(initial?.enabled ?? true)
  const [dismissible, setDismissible] = useState(initial?.dismissible ?? true)
  const [busy, setBusy] = useState(false)

  const submit = async () => {
    if (!message.trim()) { toast.error('Message is required'); return }
    setBusy(true)
    try {
      if (await onSubmit({ message: message.trim(), level, enabled, dismissible })) onClose()
    } finally {
      setBusy(false)
    }
  }

  return (
    <Sheet
      open
      onClose={onClose}
      title={initial ? 'Edit Announcement' : 'New Announcement'}
      footer={(
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="suggested" onClick={submit} busy={busy}>{submitLabel}</Button>
        </>
      )}
    >
      <PreferencesGroup>
        <TextAreaRow
          title="Message"
          value={message}
          onChange={(e) => setMessage(e.target.value)}
          placeholder="Maintenance window tonight 22:00-23:00 UTC"
          rows={3}
        />
        <ChoiceRow title="Level" value={level} choices={LEVELS.map((l) => ({ value: l, label: l }))} onChange={(v) => setLevel(v as AnnouncementLevel)} />
        <SwitchRow title="Enabled" checked={enabled} onCheckedChange={setEnabled} />
        <SwitchRow title="Dismissible" checked={dismissible} onCheckedChange={setDismissible} />
      </PreferencesGroup>
    </Sheet>
  )
}

export default function Announcements() {
  const { data, isLoading, reload } = useFetch<Announcement[]>(() => api.apiAnnouncementsGet())
  const [adding, setAdding] = useState(false)
  const [editing, setEditing] = useState<Announcement | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<Announcement | null>(null)
  const [deleting, setDeleting] = useState(false)

  const create = async (input: AnnouncementInput) => {
    try {
      await api.apiAnnouncementsPost({ TypesAnnouncement: input as Announcement })
      toast.success('Announcement created')
      reload()
      return true
    } catch (e) {
      toast.error((e as Error).message)
      return false
    }
  }

  const save = async (id: number, input: AnnouncementInput) => {
    try {
      await api.apiAnnouncementsIdPut({ id, TypesAnnouncement: input as Announcement })
      toast.success('Saved')
      reload()
      return true
    } catch (e) {
      toast.error((e as Error).message)
      return false
    }
  }

  const remove = async () => {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await api.apiAnnouncementsIdDelete({ id: deleteTarget.id })
      toast.success('Deleted')
      setDeleteTarget(null)
      reload()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setDeleting(false)
    }
  }

  if (isLoading) return <Spinner />

  const items = data ?? []

  const menuFor = (a: Announcement): MenuSections => [[{ key: 'delete', label: 'Delete…', icon: Trash2, destructive: true, onSelect: () => setDeleteTarget(a) }]]

  return (
    <div className="space-y-6">
      <PageHeader
        title="Announcements"
        action={(
          <Button variant="suggested" onClick={() => setAdding(true)}>
            <Plus className="h-4 w-4" />New Announcement…
          </Button>
        )}
        compactAction={(
          <Button variant="ghost" size="icon" onClick={() => setAdding(true)} aria-label="New Announcement…" title="New Announcement…">
            <Plus className="h-6 w-6 text-primary" />
          </Button>
        )}
      />

      {items.length === 0 ? (
        <EmptyState
          icon={<Megaphone />}
          title="No Announcements"
          action={<Button onClick={() => setAdding(true)}>New Announcement…</Button>}
        />
      ) : (
        <Table inset>
          <TableHeader>
            <TableRow>
              <TableHead>Message</TableHead>
              <TableHead priority={2}>Level</TableHead>
              <TableHead priority={3}>Status</TableHead>
              <TableHead className="w-[1%]"><span className="sr-only">Actions</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {items.map((a) => (
              <TableRow key={a.id} openLabel={a.message} onClick={() => setEditing(a)} rowMenu={menuFor(a)}>
                <TableCell data-title className="whitespace-pre-wrap break-words">{a.message}</TableCell>
                <TableCell><Badge variant="outline">{a.level}</Badge></TableCell>
                <TableCell>{a.enabled ? <span className="text-muted-foreground">Enabled</span> : <Badge variant="secondary">disabled</Badge>}</TableCell>
                <TableCell className="w-[1%] whitespace-nowrap text-right">
                  <MenuButton label="Actions for Announcement" tooltip="Actions" sections={menuFor(a)} align="end">
                    <Ellipsis className="h-4 w-4" aria-hidden="true" />
                  </MenuButton>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      {adding && <AnnouncementSheet submitLabel="Create" onSubmit={create} onClose={() => setAdding(false)} />}
      {editing && (
        <AnnouncementSheet
          key={editing.id}
          initial={editing}
          submitLabel="Save"
          onSubmit={(input) => save(editing.id, input)}
          onClose={() => setEditing(null)}
        />
      )}

      <AlertDialog
        open={deleteTarget !== null}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={remove}
        title="Delete Announcement?"
        description="It disappears for every user immediately"
        confirmLabel="Delete"
        cancelLabel="Cancel"
        busy={deleting}
        destructive
      />
    </div>
  )
}
