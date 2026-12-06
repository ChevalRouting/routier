import type { TypesFriendInfo as FriendInfo } from '@/api'
import { api } from '@/lib/client'
import { Button, EntryRow, PreferencesGroup, Row, Sheet, SwitchRow } from 'cheval-ui'
import { useState } from 'react'
import { toast } from 'sonner'

type AddFriendSheetShape = { onClose: () => void; onAdded: () => void }

export function AddFriendSheet({ onClose, onAdded }: AddFriendSheetShape) {
  const [url, setUrl] = useState('')
  const [token, setToken] = useState('')
  const [tlsSkip, setTlsSkip] = useState(true)
  const [name, setName] = useState('')
  const [added, setAdded] = useState<FriendInfo | null>(null)
  const [busy, setBusy] = useState(false)

  const doAdd = async () => {
    if (!name || !url || !token) { toast.error('Name, URL and token are required'); return }
    setBusy(true)
    try {
      const info = await api.apiFriendsPost({ TypesAddFriendRequest: { name, url, token, tls_skip_verify: tlsSkip } })
      onAdded()
      if (info.fingerprint && !info.paired) {
        setAdded(info)
      } else {
        toast.success(info.fingerprint ? `Added friend ${name}` : `Added ${name} (unreachable, verify later)`)
        onClose()
      }
    } catch (err) {
      toast.error((err as Error).message)
    } finally { setBusy(false) }
  }

  const doVerify = async () => {
    if (!added) return
    setBusy(true)
    try {
      await api.apiFriendsNamePairPost({ name: added.name, TypesVerifyFriendRequest: { fingerprint: added.fingerprint } })
      toast.success(`Paired with ${added.name}: encryption established`)
      onAdded()
      onClose()
    } catch (err) {
      toast.error((err as Error).message)
    } finally { setBusy(false) }
  }

  if (added) {
    return (
      <Sheet
        open
        onClose={onClose}
        title="Add Friend"
        dirty={false}
        footer={
          <>
            <Button variant="outline" onClick={onClose}>Verify Later</Button>
            <Button variant="suggested" onClick={doVerify} busy={busy}>Verify &amp; Pair</Button>
          </>
        }
      >
        <PreferencesGroup description="Verify the fingerprint out of band before pairing">
          <Row title="Friend"><span className="font-mono">{added.name}</span></Row>
          {added.hostname && <Row title="Hostname"><span className="font-mono">{added.hostname}</span></Row>}
          <Row title="Fingerprint"><span className="font-mono text-xs break-all">{added.fingerprint}</span></Row>
        </PreferencesGroup>
      </Sheet>
    )
  }

  return (
    <Sheet
      open
      onClose={onClose}
      title="Add Friend"
      footer={
        <>
          <Button variant="outline" onClick={onClose}>Cancel</Button>
          <Button variant="suggested" onClick={doAdd} busy={busy}>Add Friend</Button>
        </>
      }
    >
      <PreferencesGroup>
        <EntryRow title="Friend Name" value={name} onChange={(e) => setName(e.target.value)}
          placeholder="edge-b" className="font-mono" autoFocus />
        <EntryRow title="URL" value={url} onChange={(e) => setUrl(e.target.value)}
          placeholder="https://10.0.0.2:8080" className="font-mono" />
        <EntryRow title="Shared Token" type="password" value={token} onChange={(e) => setToken(e.target.value)}
          placeholder="bearer token shared by both nodes" className="font-mono" />
        <SwitchRow title="Skip TLS Verification" checked={tlsSkip} onCheckedChange={setTlsSkip} />
      </PreferencesGroup>
    </Sheet>
  )
}
