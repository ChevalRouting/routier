import { OnStateChange, ROOT_LOGIN_OPTS, SSHConfig, SSHVRFConfig, TCP_FWD_OPTS, YES_NO } from '@/components/system-config/shared'
import { SSHIface, SSHVRFInstances } from '@/components/system-config/SSHVRFInstances'
import { api } from '@/lib/client'
import { useDataRefresh } from '@/lib/dataVersion'
import { useFetch } from '@/lib/useFetch'
import { usePageSave } from '@/lib/usePageSave'
import { ComboRow, EntryRow, IntegerEntryRow, PreferencesGroup, Select, SelectContent, SelectItem, SelectTrigger, SelectValue, Spinner, TagInput } from 'cheval-ui'
import { useCallback, useEffect, useState } from 'react'

type SSHTabShape = { onStateChange: OnStateChange }

export function SSHTab({ onStateChange }: SSHTabShape) {
  const { data, isLoading } = useFetch<SSHConfig>(() => api.apiConfigSectionGet({ section: 'ssh' }) as Promise<SSHConfig>)
  const { data: vrfData } = useFetch<Record<string, unknown> | null>(() => api.apiConfigSectionGet({ section: 'vrfs' }) as Promise<Record<string, unknown> | null>)
  const { data: ifaceData } = useFetch<Record<string, SSHIface> | null>(() => api.apiConfigSectionGet({ section: 'interfaces' }) as Promise<Record<string, SSHIface> | null>)
  const [port, setPort] = useState('')
  const [permitRootLogin, setPermitRootLogin] = useState('')
  const [passwordAuth, setPasswordAuth] = useState('')
  const [pubkeyAuth, setPubkeyAuth] = useState('')
  const [allowTcpForwarding, setAllowTcpForwarding] = useState('')
  const [x11Forwarding, setX11Forwarding] = useState('')
  const [maxAuthTries, setMaxAuthTries] = useState('')
  const [loginGraceTime, setLoginGraceTime] = useState('')
  const [clientAliveInterval, setClientAliveInterval] = useState('')
  const [clientAliveCountMax, setClientAliveCountMax] = useState('')
  const [allowUsers, setAllowUsers] = useState<string[]>([])
  const [allowGroups, setAllowGroups] = useState<string[]>([])
  const [banner, setBanner] = useState('')
  const [vrfs, setVrfs] = useState<Record<string, SSHVRFConfig>>({})
  const [initialized, setInitialized] = useState(false)
  const { isDirty, markDirty, save, saving } = usePageSave('ssh')
  useDataRefresh(() => setInitialized(false))

  useEffect(() => {
    if (data !== null && !initialized) {
      setPort(data?.port ? String(data.port) : '')
      setPermitRootLogin(data?.permit_root_login ?? ''); setPasswordAuth(data?.password_auth ?? '')
      setPubkeyAuth(data?.pubkey_auth ?? ''); setAllowTcpForwarding(data?.allow_tcp_forwarding ?? '')
      setX11Forwarding(data?.x11_forwarding ?? ''); setMaxAuthTries(data?.max_auth_tries ? String(data.max_auth_tries) : '')
      setLoginGraceTime(data?.login_grace_time ? String(data.login_grace_time) : '')
      setClientAliveInterval(data?.client_alive_interval ? String(data.client_alive_interval) : '')
      setClientAliveCountMax(data?.client_alive_count_max ? String(data.client_alive_count_max) : '')
      setAllowUsers(data?.allow_users ?? []); setAllowGroups(data?.allow_groups ?? [])
      setBanner(data?.banner ?? ''); setVrfs(data?.vrfs ?? {}); setInitialized(true)
    }
  }, [data, initialized])

  const buildPayload = useCallback((): SSHConfig | null => {
    const cfg: SSHConfig = {}
    const p = parseInt(port); if (!isNaN(p) && p > 0) cfg.port = p
    if (permitRootLogin) cfg.permit_root_login = permitRootLogin
    if (passwordAuth) cfg.password_auth = passwordAuth
    if (pubkeyAuth) cfg.pubkey_auth = pubkeyAuth
    if (allowTcpForwarding) cfg.allow_tcp_forwarding = allowTcpForwarding
    if (x11Forwarding) cfg.x11_forwarding = x11Forwarding
    const mat = parseInt(maxAuthTries); if (!isNaN(mat) && mat > 0) cfg.max_auth_tries = mat
    const lgt = parseInt(loginGraceTime); if (!isNaN(lgt) && lgt > 0) cfg.login_grace_time = lgt
    const cai = parseInt(clientAliveInterval); if (!isNaN(cai) && cai >= 0) cfg.client_alive_interval = cai
    const cac = parseInt(clientAliveCountMax); if (!isNaN(cac) && cac >= 0) cfg.client_alive_count_max = cac
    if (allowUsers.length > 0) cfg.allow_users = allowUsers
    if (allowGroups.length > 0) cfg.allow_groups = allowGroups
    if (banner) cfg.banner = banner
    if (Object.keys(vrfs).length > 0) cfg.vrfs = vrfs
    return Object.keys(cfg).length === 0 ? null : cfg
  }, [port, permitRootLogin, passwordAuth, pubkeyAuth, allowTcpForwarding, x11Forwarding, maxAuthTries, loginGraceTime, clientAliveInterval, clientAliveCountMax, allowUsers, allowGroups, banner, vrfs])

  const handleSave = useCallback(() => save(buildPayload()), [save, buildPayload])
  useEffect(() => { onStateChange({ isDirty, saving, save: handleSave }) }, [isDirty, saving, handleSave, onStateChange])

  const sel = (value: string, onChange: (v: string) => void) => ({
    value: value || '_none',
    onValueChange: (v: string) => { onChange(v === '_none' ? '' : v); markDirty() },
  })

  const optionSelect = (value: string, onChange: (v: string) => void, opts: string[]) => (
    <Select {...sel(value, onChange)}>
      <SelectTrigger><SelectValue /></SelectTrigger>
      <SelectContent>
        <SelectItem value="_none">(default)</SelectItem>
        {opts.map((v) => <SelectItem key={v} value={v}>{v}</SelectItem>)}
      </SelectContent>
    </Select>
  )

  const intRow = (value: string, set: (v: string) => void) => ({
    optional: true as const,
    value: value ? Number(value) : null,
    onValueChange: (v: number | null) => { set(v === null ? '' : String(v)); markDirty() },
  })

  const SECONDS = [{ label: 's', factor: 1 }, { label: 'min', factor: 60 }]

  const handleVrfs = (next: Record<string, SSHVRFConfig>) => { setVrfs(next); markDirty() }

  if (isLoading) return <Spinner />

  return (
    <div className="max-w-3xl space-y-6">
      <PreferencesGroup title="Connection">
        <IntegerEntryRow title="Port" min={1} max={65535} {...intRow(port, setPort)} placeholder="22" />
        <IntegerEntryRow title="Max Auth Tries" min={1} {...intRow(maxAuthTries, setMaxAuthTries)} placeholder="6" />
        <IntegerEntryRow title="Login Grace Time" min={1} units={SECONDS} {...intRow(loginGraceTime, setLoginGraceTime)} placeholder="120" />
        <IntegerEntryRow title="Client Alive Interval" min={0} units={SECONDS} {...intRow(clientAliveInterval, setClientAliveInterval)} placeholder="0" />
        <IntegerEntryRow title="Client Alive Count Max" min={0} {...intRow(clientAliveCountMax, setClientAliveCountMax)} placeholder="3" />
      </PreferencesGroup>

      <PreferencesGroup title="Authentication">
        <ComboRow title="Permit Root Login">{optionSelect(permitRootLogin, setPermitRootLogin, ROOT_LOGIN_OPTS)}</ComboRow>
        <ComboRow title="Password Authentication">{optionSelect(passwordAuth, setPasswordAuth, YES_NO)}</ComboRow>
        <ComboRow title="Pubkey Authentication">{optionSelect(pubkeyAuth, setPubkeyAuth, YES_NO)}</ComboRow>
      </PreferencesGroup>

      <PreferencesGroup title="Forwarding">
        <ComboRow title="Allow TCP Forwarding">{optionSelect(allowTcpForwarding, setAllowTcpForwarding, TCP_FWD_OPTS)}</ComboRow>
        <ComboRow title="X11 Forwarding">{optionSelect(x11Forwarding, setX11Forwarding, YES_NO)}</ComboRow>
      </PreferencesGroup>

      <PreferencesGroup title="Access" description="Empty lists allow every user or group">
        <ComboRow title="Allow Users">
          <TagInput label="Allow Users" values={allowUsers} onChange={(v) => { setAllowUsers(v); markDirty() }} placeholder="username" mono />
        </ComboRow>
        <ComboRow title="Allow Groups">
          <TagInput label="Allow Groups" values={allowGroups} onChange={(v) => { setAllowGroups(v); markDirty() }} placeholder="groupname" mono />
        </ComboRow>
      </PreferencesGroup>

      <PreferencesGroup title="Banner" description="Sent to clients before authentication">
        <EntryRow title="Banner File" value={banner} onChange={(e) => { setBanner(e.target.value); markDirty() }} placeholder="/etc/issue.net" className="font-mono" />
      </PreferencesGroup>

      <SSHVRFInstances instances={vrfs} vrfNames={Object.keys(vrfData ?? {})} ifaces={ifaceData ?? {}} mainPort={port} onChange={handleVrfs} />
    </div>
  )
}
