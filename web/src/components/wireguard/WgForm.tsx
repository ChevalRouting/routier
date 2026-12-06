import { AccordionList } from '@/components/ui/AccordionList'
import { api } from '@/lib/client'
import { checkCIDR } from '@/lib/validate'
import { Button, ChoiceRow, ComboRow, CopyButton, EntryRow, IntegerEntryRow, PreferencesGroup, Segmented, SwitchRow, TagInput, Row } from 'cheval-ui'
import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { PeerActions, PeerBody, PeerSummary } from './PeerRow'
import { emptyPeer, KeyRow, WgIface, WgPeer } from './shared'

interface WorkingPeer { uid: string; p: WgPeer }

export interface WgFormProps {
  name: string
  iface: WgIface
  vrfNames: string[]
  onChange: (updated: WgIface) => void
  onNameChange?: (n: string) => void
}

export function WgForm({ name, iface, vrfNames, onChange, onNameChange }: WgFormProps) {
  const [peerItems, setPeerItems] = useState<WorkingPeer[]>(() => (iface.peers ?? []).map((p) => ({ uid: crypto.randomUUID(), p })))
  const [keyMode, setKeyMode] = useState<'inline' | 'file'>(iface.private_key_file ? 'file' : 'inline')
  const [tableMode, setTableMode] = useState<'off' | 'auto' | 'custom'>(
    iface.table === 'off' ? 'off' : iface.table === 'auto' ? 'auto' : 'custom'
  )
  const [generatingKey, setGeneratingKey] = useState(false)
  const [serverPubKey, setServerPubKey] = useState('')

  const set = <K extends keyof WgIface>(key: K, val: WgIface[K]) =>
    onChange({ ...iface, [key]: val })

  useEffect(() => {
    const pk = iface.private_key
    if (!pk || pk.length < 40) { setServerPubKey(''); return }
    api.apiWireguardPubkeyPost({ body: pk })
      .then((r) => setServerPubKey(r.public_key ?? ''))
      .catch(() => setServerPubKey(''))
  }, [iface.private_key])

  const generateKey = async () => {
    setGeneratingKey(true)
    try {
      const { private_key, public_key } = await api.apiWireguardKeygenPost()
      onChange({ ...iface, private_key, private_key_file: '' })
      setKeyMode('inline')
      setServerPubKey(public_key ?? '')
      toast.success('New key pair generated')
    } catch {
      toast.error('Key generation failed')
    } finally {
      setGeneratingKey(false)
    }
  }

  const switchKeyMode = (mode: 'inline' | 'file') => {
    setKeyMode(mode)
    onChange({ ...iface, private_key: '', private_key_file: '' })
    setServerPubKey('')
  }

  const switchTableMode = (mode: 'off' | 'auto' | 'custom') => {
    setTableMode(mode)
    if (mode !== 'custom') onChange({ ...iface, table: mode })
    else onChange({ ...iface, table: '' })
  }

  const switchVrf = (vrf: string | undefined) => {
    if (vrf) setTableMode('off')
    onChange({ ...iface, vrf, table: vrf ? 'off' : iface.table })
  }

  const commitPeers = (next: WorkingPeer[]) => {
    setPeerItems(next)
    onChange({ ...iface, peers: next.map((x) => x.p) })
  }
  const updatePeer = (uid: string, peer: WgPeer) => commitPeers(peerItems.map((x) => (x.uid === uid ? { ...x, p: peer } : x)))
  const deletePeer = (uid: string) => commitPeers(peerItems.filter((x) => x.uid !== uid))
  const addPeer = () => commitPeers([...peerItems, { uid: crypto.randomUUID(), p: emptyPeer() }])

  return (
    <>
      <PreferencesGroup>
        {onNameChange !== undefined && (
          <EntryRow title="Name" autoFocus value={name} onChange={(e) => onNameChange(e.target.value)}
            placeholder="wg0" className="font-mono" />
        )}
        <IntegerEntryRow title="Listen Port" optional min={1} max={65535} value={iface.listen_port || null}
          onValueChange={(v) => set('listen_port', v ?? 51820)} placeholder="51820" />
        <IntegerEntryRow title="MTU (0 = auto)" optional min={576} max={9000} value={iface.mtu || null}
          onValueChange={(v) => set('mtu', v ?? 0)} placeholder="0" />
        <ChoiceRow
          title="Routing Table"
          value={tableMode}
          choices={[{ value: 'auto', label: 'auto' }, { value: 'off', label: 'off' }, { value: 'custom', label: 'custom…' }]}
          onChange={(v) => switchTableMode(v as 'off' | 'auto' | 'custom')}
        />
        {tableMode === 'custom' && (
          <IntegerEntryRow title="Custom Table Number" optional min={1} max={4294967295} stepper={false} value={iface.table ? Number(iface.table) : null}
            onValueChange={(v) => set('table', v === null ? '' : String(v))}
            placeholder="Table #" />
        )}
        <ChoiceRow
          title="VRF"
          help="Requires the routing table off; route peers with VRF static routes"
          value={iface.vrf || ''}
          choices={[{ value: '', label: '- none -' }, ...vrfNames.map((n) => ({ value: n, label: n }))]}
          onChange={(v) => switchVrf(v || undefined)}
        />
        <SwitchRow title="Allow Inbound"
          subtitle="Open this interface's listen port in the firewall (routier input chain)"
          checked={iface.allow_inbound ?? false}
          onCheckedChange={(v) => set('allow_inbound', v)} />
      </PreferencesGroup>

      <PreferencesGroup
        title="Private Key"
        header={(
          <div className="flex items-center gap-2">
            <Segmented
              value={keyMode}
              onChange={switchKeyMode}
              options={[{ value: 'inline', label: 'Inline' }, { value: 'file', label: 'File' }]}
            />
            {keyMode === 'inline' && (
              <Button onClick={generateKey} busy={generatingKey}>Generate</Button>
            )}
          </div>
        )}
      >
        {keyMode === 'inline' ? (
          <>
            <KeyRow title="Private Key" value={iface.private_key} onChange={(v) => set('private_key', v)} placeholder="Base64 private key" />
            {serverPubKey && (
              <Row title="Public Key">
                <span className="truncate font-mono text-sm">{serverPubKey}</span>
                <CopyButton text={serverPubKey} />
              </Row>
            )}
          </>
        ) : (
          <EntryRow title="Key File" value={iface.private_key_file} onChange={(e) => set('private_key_file', e.target.value)} className="font-mono" placeholder="/etc/wireguard/private.key" />
        )}
      </PreferencesGroup>

      <PreferencesGroup>
        <ComboRow title="Addresses">
          <TagInput values={iface.addresses} onChange={(v) => set('addresses', v)} placeholder="10.0.0.1/24" mono validate={checkCIDR} />
        </ComboRow>
      </PreferencesGroup>

      <PreferencesGroup title="Hooks">
        {(
          [['pre_up', 'PreUp'], ['post_up', 'PostUp'], ['pre_down', 'PreDown'], ['post_down', 'PostDown']] as [keyof WgIface, string][]
        ).map(([key, label]) => (
          <ComboRow key={key} title={label}>
            <TagInput values={iface[key] as string[]} onChange={(v) => set(key, v)} placeholder="command or script" mono />
          </ComboRow>
        ))}
      </PreferencesGroup>

      <AccordionList
        items={peerItems}
        getId={(x) => x.uid}
        description="Peers"
        addLabel="Add Peer"
        onAdd={addPeer}
        onRemove={(x) => deletePeer(x.uid)}
        emptyTitle="No Peers"
        renderSummary={(x) => <PeerSummary peer={x.p} />}
        renderActions={(x) => (
          <PeerActions
            peer={x.p}
            serverPubKey={serverPubKey}
            serverPort={iface.listen_port}
            serverAddresses={iface.addresses ?? []}
            ifaceName={name}
            onChange={(u) => updatePeer(x.uid, u)}
          />
        )}
        renderBody={(x) => <PeerBody peer={x.p} onChange={(u) => updatePeer(x.uid, u)} />}
      />
    </>
  )
}
