import { ListenBuilder } from '@/components/dns-config/ListenBuilder'
import { ROOT_LOGIN_OPTS, SSHVRFConfig, YES_NO } from '@/components/system-config/shared'
import { EntityRow } from '@/components/ui/EntityRow'
import { checkPort } from '@/lib/validate'
import { Badge, Button, ComboRow, EmptyState, EntryRow, PreferencesGroup, Select, SelectContent, SelectItem, SelectTrigger, SelectValue, Sheet, SwitchRow, TagInput } from 'cheval-ui'
import { Plus } from 'lucide-react'
import { useState } from 'react'

export type SSHIface = { vrf?: string; addresses?: string[] }

type SSHVRFFormShape = {
  name: string
  instance: SSHVRFConfig
  vrfChoices?: string[]
  ifaces: Record<string, SSHIface>
  mainPort: string
  onName?: (v: string) => void
  onChange: (v: SSHVRFConfig) => void
  onAdd?: () => void
  onDone: () => void
}

type SSHVRFRowShape = {
  name: string
  instance: SSHVRFConfig
  onEdit: () => void
  onDelete: () => void
}

type SSHVRFInstancesShape = {
  instances: Record<string, SSHVRFConfig>
  vrfNames: string[]
  ifaces: Record<string, SSHIface>
  mainPort: string
  onChange: (v: Record<string, SSHVRFConfig>) => void
}

type InheritSelectShape = {
  value?: string
  options: string[]
  onChange: (v: string | undefined) => void
}

const INHERIT = '_inherit'

const DYNAMIC = ['dhcp', 'dhcp4', 'dhcp6', 'slaac']

function vrfInterfaces(ifaces: Record<string, SSHIface>, vrf: string): string[] {
  return Object.entries(ifaces).filter(([, iface]) => iface?.vrf === vrf).map(([name]) => name).sort()
}

function vrfListenOptions(ifaces: Record<string, SSHIface>, vrf: string): string[] {
  return vrfInterfaces(ifaces, vrf).filter((name) => (ifaces[name]?.addresses ?? []).some((a) => !DYNAMIC.includes(a))).map((name) => `iface(${name})`)
}

function InheritSelect({ value, options, onChange }: InheritSelectShape) {
  return (
    <Select value={value || INHERIT} onValueChange={(v) => onChange(v === INHERIT ? undefined : v)}>
      <SelectTrigger><SelectValue /></SelectTrigger>
      <SelectContent>
        <SelectItem value={INHERIT}>(inherited)</SelectItem>
        {options.map((v) => <SelectItem key={v} value={v}>{v}</SelectItem>)}
      </SelectContent>
    </Select>
  )
}

export function SSHVRFForm({ name, instance, vrfChoices, ifaces, mainPort, onName, onChange, onAdd, onDone }: SSHVRFFormShape) {
  const set = (patch: Partial<SSHVRFConfig>) => onChange({ ...instance, ...patch })
  const members = vrfInterfaces(ifaces, name)
  const port = instance.port ? String(instance.port) : ''

  const handlePort = (e: React.ChangeEvent<HTMLInputElement>) => {
    const n = Number(e.target.value)
    set({ port: e.target.value && Number.isInteger(n) ? n : undefined })
  }

  return (
    <div className="space-y-5">
      <PreferencesGroup>
        {vrfChoices && onName && (
          <ComboRow title="VRF">
            <Select value={name} onValueChange={onName}>
              <SelectTrigger className="font-mono"><SelectValue /></SelectTrigger>
              <SelectContent>
                {vrfChoices.map((v) => <SelectItem key={v} value={v} className="font-mono">{v}</SelectItem>)}
              </SelectContent>
            </Select>
          </ComboRow>
        )}
        <SwitchRow title="Enabled" checked={!!instance.enabled} onCheckedChange={(v) => set({ enabled: v || undefined })} />
      </PreferencesGroup>

      <PreferencesGroup title="Listening">
        <ComboRow title="Listen Addresses" subtitle="Empty listens on every address in the VRF">
          <ListenBuilder value={instance.listen ?? []} options={vrfListenOptions(ifaces, name)} onChange={(v) => set({ listen: v.length ? v : undefined })} />
        </ComboRow>
        <EntryRow title="Port" value={port} onChange={handlePort} placeholder={`${mainPort || '22'} (inherited)`} className="font-mono" error={checkPort(port)} />
      </PreferencesGroup>

      <PreferencesGroup title="Firewall">
        <SwitchRow title="Automatic Firewall Rules" checked={!instance.disable_auto_rules} onCheckedChange={(v) => set({ disable_auto_rules: v ? undefined : true })} />
        {!instance.disable_auto_rules && (
          <ComboRow title="Open on Interfaces">
            <TagInput
              values={instance.allow_inbound ?? []}
              onChange={(v) => set({ allow_inbound: v.length ? v : undefined })}
              suggestions={members}
              validate={(v) => (members.includes(v) ? null : 'Not an interface of this VRF')}
              placeholder={members[0] ?? 'eth0'}
              mono
            />
          </ComboRow>
        )}
      </PreferencesGroup>

      <PreferencesGroup title="Authentication">
        <ComboRow title="Permit Root Login"><InheritSelect value={instance.permit_root_login} options={ROOT_LOGIN_OPTS} onChange={(v) => set({ permit_root_login: v })} /></ComboRow>
        <ComboRow title="Password Authentication"><InheritSelect value={instance.password_auth} options={YES_NO} onChange={(v) => set({ password_auth: v })} /></ComboRow>
        <ComboRow title="Pubkey Authentication"><InheritSelect value={instance.pubkey_auth} options={YES_NO} onChange={(v) => set({ pubkey_auth: v })} /></ComboRow>
        <ComboRow title="Allow Users">
          <TagInput values={instance.allow_users ?? []} onChange={(v) => set({ allow_users: v.length ? v : undefined })} placeholder="inherited" mono />
        </ComboRow>
      </PreferencesGroup>

      <div className="flex justify-end gap-2 pt-2">
        <Button variant="outline" onClick={onDone}>{onAdd ? 'Cancel' : 'Close'}</Button>
        {onAdd && <Button onClick={onAdd} disabled={!name || !!checkPort(port)}>Add Instance</Button>}
      </div>
    </div>
  )
}

export function SSHVRFRow({ name, instance, onEdit, onDelete }: SSHVRFRowShape) {
  const listen = instance.listen ?? []
  return (
    <EntityRow title={name} onOpen={onEdit} onRemove={onDelete} removeLabel="Remove Instance">
      {listen.length > 0
        ? listen.map((l) => <Badge key={l} variant="outline" className="font-mono">{l}</Badge>)
        : <span className="text-xs text-muted-foreground">All addresses</span>}
      {!!instance.port && <Badge variant="outline" className="font-mono">port {instance.port}</Badge>}
      {!instance.enabled && <Badge variant="secondary">disabled</Badge>}
    </EntityRow>
  )
}

export function SSHVRFInstances({ instances, vrfNames, ifaces, mainPort, onChange }: SSHVRFInstancesShape) {
  const [openName, setOpenName] = useState<string | null>(null)
  const [draftName, setDraftName] = useState('')
  const [draft, setDraft] = useState<SSHVRFConfig | null>(null)

  const names = Object.keys(instances).sort()
  const available = vrfNames.filter((v) => !instances[v]).sort()

  const handleAddNew = () => { setDraftName(available[0] ?? ''); setDraft({ enabled: true }) }
  const handleClose = () => { setOpenName(null); setDraft(null) }
  const handleCommitNew = () => {
    if (!draft || !draftName) return
    onChange({ ...instances, [draftName]: draft })
    handleClose()
  }
  const handleUpdate = (name: string, next: SSHVRFConfig) => onChange({ ...instances, [name]: next })
  const remove = (name: string) => {
    const next = { ...instances }
    delete next[name]
    onChange(next)
  }

  if (vrfNames.length === 0 && names.length === 0) return null

  const addButton = (
    <Button variant="outline" size="sm" onClick={handleAddNew} disabled={available.length === 0} className="gap-1.5"><Plus className="h-4 w-4" />Add Instance…</Button>
  )
  const editing = openName !== null ? instances[openName] : undefined

  return (
    <>
      {names.length === 0 ? (
        <EmptyState title="No VRF Instances" message="The main sshd serves the default VRF only" action={addButton} />
      ) : (
        <PreferencesGroup title="VRF Instances" description="Each runs its own sshd; the main sshd keeps serving the default VRF" header={addButton}>
          {names.map((name) => (
            <SSHVRFRow key={name} name={name} instance={instances[name] ?? {}} onEdit={() => setOpenName(name)} onDelete={() => remove(name)} />
          ))}
        </PreferencesGroup>
      )}

      <Sheet open={draft !== null || editing !== undefined} onClose={handleClose} title={draft ? 'Add SSH Instance' : `SSH in VRF ${openName ?? ''}`}>
        {draft && (
          <SSHVRFForm name={draftName} instance={draft} vrfChoices={available} ifaces={ifaces} mainPort={mainPort} onName={setDraftName} onChange={setDraft} onAdd={handleCommitNew} onDone={handleClose} />
        )}
        {!draft && openName !== null && editing !== undefined && (
          <SSHVRFForm name={openName} instance={editing ?? {}} ifaces={ifaces} mainPort={mainPort} onChange={(next) => handleUpdate(openName, next)} onDone={handleClose} />
        )}
      </Sheet>
    </>
  )
}
