import { DraftControls } from '@/components/DraftControls'
import { UserFields, type UserConfig, type UsersMap } from '@/components/users/UserForm'
import { api } from '@/lib/client'
import { useDataRefresh } from '@/lib/dataVersion'
import { useFetch } from '@/lib/useFetch'
import { usePageSave } from '@/lib/usePageSave'
import { EmptyState, MenuButton, PageHeader, Spinner } from 'cheval-ui'
import { Ellipsis, Trash2, UserX } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useNavigate, useParams } from 'react-router-dom'
import { toast } from 'sonner'

const BACK = { to: '/system?system-config=users', label: 'Users', history: true }

export default function UserDetail() {
  const { name = '' } = useParams()
  const navigate = useNavigate()
  const { data, isLoading, reload } = useFetch<UsersMap>(() => api.apiConfigSectionGet({ section: 'users' }) as Promise<UsersMap>)
  const [users, setUsers] = useState<UsersMap | null>(null)
  const { isDirty, markDirty, save, saving, reset } = usePageSave('users')
  useDataRefresh(() => setUsers(null))

  useEffect(() => { if (data && users === null) setUsers(data) }, [data, users])

  if (isLoading || users === null) return <Spinner />

  const user = users[name]
  if (!user) {
    return (
      <div className="space-y-6">
        <PageHeader title={name} back={BACK} />
        <EmptyState icon={<UserX />} title="User Not Found" message={`No user named ${name}`} />
      </div>
    )
  }

  const update = (u: UserConfig) => { setUsers({ ...users, [name]: u }); markDirty() }

  const remove = async () => {
    const next = { ...users }
    delete next[name]
    try {
      await api.apiConfigSectionPut({ section: 'users', body: next })
      toast.success(`User "${name}" removed, apply to activate`)
      navigate('/system?system-config=users')
    } catch (err: unknown) {
      toast.error((err as Error).message || 'Failed to remove user')
    }
  }

  const handleCancel = () => { setUsers(null); reset(); reload(true) }

  return (
    <div className="space-y-6">
      <PageHeader title={name} description="System user account" back={BACK} action={
        <div className="flex items-center gap-2">
          <DraftControls isDirty={isDirty} saving={saving} onClick={() => save(users)} onCancel={handleCancel} />
          <MenuButton label="More Actions" sections={[[{ key: 'delete', label: 'Delete User', icon: Trash2, destructive: true, onSelect: () => { void remove() } }]]}>
            <Ellipsis className="h-4 w-4" />
          </MenuButton>
        </div>
      } />
      <div className="max-w-3xl">
        <UserFields user={user} onChange={update} />
      </div>
    </div>
  )
}
