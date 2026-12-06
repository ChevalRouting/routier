import type { TypesAPIKey } from '@/api'
import { api } from '@/lib/client'
import { useFetch } from '@/lib/useFetch'
import { AlertDialog, Badge, Button, CopyButton, Dialog, EmptyState, EntryRow, MenuButton, type MenuSections, PreferencesGroup, Sheet, Spinner, SwitchRow, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { Ellipsis, KeyRound, Trash2 } from 'lucide-react'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'

type CreatedKeyShape = { name: string; token: string; readOnly: boolean }

type ApiKeysTabShape = { onActionChange: (a: React.ReactNode) => void }

export function ApiKeysTab({ onActionChange }: ApiKeysTabShape) {
  const { data, isLoading, reload } = useFetch(() => api.apiAuthApiKeysGet())
  const [name, setName] = useState('')
  const [readOnly, setReadOnly] = useState(false)
  const [creating, setCreating] = useState(false)
  const [created, setCreated] = useState<CreatedKeyShape | null>(null)
  const [revoke, setRevoke] = useState<TypesAPIKey | null>(null)
  const [busy, setBusy] = useState<string | null>(null)
  const [createOpen, setCreateOpen] = useState(false)

  const keys = (data ?? []).filter((k) => !k.revoked_at)

  const create = () => {
    const trimmed = name.trim()
    if (!trimmed) return
    setCreating(true)
    api.apiAuthApiKeysPost({ TypesCreateAPIKeyRequest: { name: trimmed, read_only: readOnly } })
      .then((res) => {
        const token = res.token ?? ''
        setCreated({ name: trimmed, token, readOnly })
        setCreateOpen(false)
        setName('')
        setReadOnly(false)
        reload()
      })
      .catch((e) => toast.error(`Create failed: ${e.message}`))
      .finally(() => setCreating(false))
  }

  const doRevoke = () => {
    const k = revoke
    if (!k) return
    setRevoke(null)
    setBusy(k.id)
    api.apiAuthApiKeysIdDelete({ id: k.id })
      .then(() => { toast.success('API key revoked'); reload() })
      .catch((e) => toast.error(`Revoke failed: ${e.message}`))
      .finally(() => setBusy(null))
  }

  const closeCreate = () => { setCreateOpen(false); setName(''); setReadOnly(false) }

  useEffect(() => {
    onActionChange(<Button variant="suggested" onClick={() => setCreateOpen(true)}>Generate Key…</Button>)
    return () => onActionChange(null)
  }, [onActionChange])

  const keyMenu = (k: TypesAPIKey): MenuSections => [
    [{ key: 'revoke', label: 'Revoke…', icon: Trash2, destructive: true, disabled: busy === k.id, onSelect: () => setRevoke(k) }],
  ]

  return (
    <div className="space-y-4">
      <p className="px-1 text-sm text-muted-foreground">
        API keys authenticate programmatic clients such as <code className="font-mono">routier-mcp</code> using a{' '}
        <code className="font-mono">Bearer</code> token. They cannot manage authentication credentials. A read-only key
        can only read: it cannot change or apply configuration, and secrets in the configuration it reads are redacted. The full token is
        shown only once at creation.
      </p>

      {isLoading ? <Spinner /> : keys.length === 0 ? (
        <EmptyState
          icon={<KeyRound />}
          title="No API Keys"
        />
      ) : (
        <Table>
          <TableHeader>
            <TableRow><TableHead>Name</TableHead><TableHead>Access</TableHead><TableHead priority={2}>Prefix</TableHead><TableHead priority={2}>Created</TableHead><TableHead priority={3}>Created By</TableHead><TableHead className="w-10"><span className="sr-only">Actions</span></TableHead></TableRow>
          </TableHeader>
          <TableBody>
            {keys.map((k) => (
              <TableRow key={k.id} rowMenu={keyMenu(k)}>
                <TableCell data-title>{k.name}</TableCell>
                <TableCell>
                  <Badge variant={k.read_only ? 'neutral' : 'info'}>{k.read_only ? 'Read Only' : 'Full Access'}</Badge>
                </TableCell>
                <TableCell className="font-mono text-xs text-muted-foreground">{k.prefix}…</TableCell>
                <TableCell className="font-mono text-xs">{new Date(k.created_at * 1000).toLocaleString()}</TableCell>
                <TableCell className="text-muted-foreground">{k.created_by}</TableCell>
                <TableCell data-wide className="text-right">
                  <MenuButton label={`Actions for ${k.name}`} sections={keyMenu(k)} align="end">
                    <Ellipsis className="h-4 w-4" />
                  </MenuButton>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}

      <Dialog open={!!created} onClose={() => setCreated(null)} title="API Key Created">
        <div className="space-y-3">
          <p className="text-sm text-muted-foreground">
            Copy the {created?.readOnly ? 'read-only ' : ''}token for <span className="font-medium text-foreground">{created?.name}</span> now, it is not shown again
          </p>
          <div className="flex items-center gap-2 rounded-[var(--radius-control)] border border-field-border bg-field p-2 pl-3">
            <code className="flex-1 overflow-auto whitespace-nowrap font-mono text-xs text-foreground">{created?.token}</code>
            <CopyButton text={created?.token ?? ''} />
          </div>
        </div>
      </Dialog>

      <Sheet
        open={createOpen}
        onClose={closeCreate}
        title="New API Key"
        footer={
          <>
            <Button variant="outline" onClick={closeCreate} disabled={creating}>Cancel</Button>
            <Button variant="suggested" onClick={create} disabled={!name.trim()} busy={creating}>Generate Key</Button>
          </>
        }
      >
        <PreferencesGroup>
          <EntryRow
            title="Name"
            value={name}
            onChange={(e) => setName(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter') create() }}
            placeholder="edge-a-mcp"
            autoFocus
            disabled={creating}
          />
          <SwitchRow title="Read Only" subtitle="Cannot change or apply configuration; secrets are redacted" checked={readOnly} onCheckedChange={setReadOnly} disabled={creating} />
        </PreferencesGroup>
      </Sheet>

      <AlertDialog
        open={!!revoke}
        onCancel={() => setRevoke(null)}
        onConfirm={doRevoke}
        title="Revoke API Key?"
        description={revoke ? `Clients using "${revoke.name}" will immediately lose access. This cannot be undone.` : undefined}
        confirmLabel="Revoke"
        cancelLabel="Cancel"
        destructive
      />
    </div>
  )
}
