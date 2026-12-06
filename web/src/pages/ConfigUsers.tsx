import { defaultUser, isAdmin, type UsersMap } from '@/components/users/UserForm'
import { api } from '@/lib/client'
import { useFetch } from '@/lib/useFetch'
import { Badge, Button, EmptyState, EntryRow, PageHeader, Pagination, PreferencesGroup, ReloadButton, Row, Sheet, Spinner, usePagination } from 'cheval-ui'
import { KeyRound, Users } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { toast } from 'sonner'

type UserRowShape = { username: string; user: UsersMap[string]; onOpen: () => void }

type ConfigUsersShape = { embedded?: boolean; onActionChange?: (a: React.ReactNode) => void }

function UserRow({ username, user, onOpen }: UserRowShape) {
  const keyCount = (user.ssh_keys ?? []).length
  return (
    <Row title={<span className="font-mono">{username}</span>} onClick={onOpen}>
      {isAdmin(user) && <Badge variant="default">admin</Badge>}
      {user.system && <Badge variant="neutral">system</Badge>}
      {!user.password_hash && username !== 'routier' && <Badge variant="neutral">no password</Badge>}
      {keyCount > 0 && <Badge variant="neutral" className="gap-1"><KeyRound className="h-3 w-3" />{keyCount}</Badge>}
    </Row>
  )
}

export default function ConfigUsers({ embedded = false, onActionChange }: ConfigUsersShape = {}) {
  const navigate = useNavigate()
  const { data, isLoading, reload } = useFetch<UsersMap>(() => api.apiConfigSectionGet({ section: 'users' }) as Promise<UsersMap>)
  const [newName, setNewName] = useState('')
  const [adding, setAdding] = useState(false)
  const [addOpen, setAddOpen] = useState(false)

  const current: UsersMap = data ?? {}
  const names = Object.keys(current)
  const { page, setPage, totalPages, pageItems, total, pageSize } = usePagination(names, 15)

  const add = async () => {
    const name = newName.trim()
    if (adding) return
    if (!name) { toast.error('Please enter a username'); return }
    if (current[name]) { toast.error(`User "${name}" already exists`); return }
    setAdding(true)
    try {
      await api.apiConfigSectionPut({ section: 'users', body: { ...current, [name]: defaultUser() } })
      navigate(`/system/users/${encodeURIComponent(name)}`)
    } catch (err: unknown) {
      toast.error((err as Error).message || 'Failed to add user')
      setAdding(false)
    }
  }

  const closeAdd = () => { setAddOpen(false); setNewName('') }

  const actions = useMemo(() => (
    <div className="flex items-center gap-2">
      <ReloadButton onClick={() => reload()} />
      <Button variant="suggested" onClick={() => setAddOpen(true)}>Add User…</Button>
    </div>
  ), [reload])

  useEffect(() => {
    onActionChange?.(actions)
    return () => onActionChange?.(null)
  }, [actions, onActionChange])

  if (isLoading) return <Spinner />

  return (
    <div className="space-y-6">
      {!embedded && <PageHeader title="Users" action={actions} />}
      {embedded && !onActionChange && actions}

      {names.length === 0 ? (
        <div className="mx-auto w-full max-w-2xl">
          <EmptyState icon={<Users />} title="No Users" action={<Button variant="suggested" onClick={() => setAddOpen(true)}>Add User…</Button>} />
        </div>
      ) : (
        <PreferencesGroup title="Users">
          {pageItems.map((username) => (
            <UserRow key={username} username={username} user={current[username]} onOpen={() => navigate(`/system/users/${encodeURIComponent(username)}`)} />
          ))}
        </PreferencesGroup>
      )}

      <Pagination page={page} totalPages={totalPages} total={total} pageSize={pageSize} onPage={setPage} unit="users" />

      <Sheet
        open={addOpen}
        onClose={closeAdd}
        title="New User"
        footer={
          <>
            <Button variant="outline" onClick={closeAdd} disabled={adding}>Cancel</Button>
            <Button variant="suggested" onClick={add} disabled={!newName.trim()} busy={adding}>Add User</Button>
          </>
        }
      >
        <PreferencesGroup>
          <EntryRow
            title="Username"
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter' && !adding) add() }}
            placeholder="username"
            autoComplete="off"
            autoFocus
            disabled={adding}
            className="font-mono"
          />
        </PreferencesGroup>
      </Sheet>
    </div>
  )
}
