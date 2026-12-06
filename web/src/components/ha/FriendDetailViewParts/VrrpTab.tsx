import type {
  TypesVRRPInstanceStatus as VRRPInstanceStatus
} from '@/api'
import { LoadingState, VrrpConfigInstance } from '@/components/ha/FriendDetailView'
import { api } from '@/lib/client'
import { useFetch } from '@/lib/useFetch'
import { Badge, Button, ComboRow, EmptyState, IntegerEntryRow, MenuButton, type MenuSections, PreferencesGroup, Select, SelectContent, SelectItem, SelectTrigger, SelectValue, StateChip, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow, TagInput } from 'cheval-ui'
import { Ellipsis, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

type VrrpTabShape = { friendName: string; vrrpStatus: VRRPInstanceStatus[] }

type HaShape = { vrrp?: VrrpConfigInstance[] }

type FriendVrrpShape = { iface: string; v: VrrpConfigInstance }

type UpdatedShape = { vrrp?: VrrpConfigInstance[] }

export function VrrpTab({ friendName, vrrpStatus }: VrrpTabShape) {
  const { data: cfg, error: cfgError, reload } = useFetch(() => api.apiConfigGet() as unknown as Promise<Record<string, unknown>>)
  const ha = (cfg?.ha ?? {}) as HaShape
  const interfaceNames = Object.keys((cfg?.interfaces ?? {}) as Record<string, unknown>)

  const friendVrrp: FriendVrrpShape[] = []
  for (const v of ha.vrrp ?? []) {
    if (v.friend === friendName) friendVrrp.push({ iface: v.interface ?? '', v })
  }

  const { data: friendIfaces } = useFetch(() => api.apiFriendsNameInterfacesGet({ name: friendName }))

  const [localIface, setLocalIface] = useState('')
  const [friendIface, setFriendIface] = useState('')
  const [vrid, setVrid] = useState<number | null>(null)
  const [vips, setVips] = useState<string[]>([])
  const [priority, setPriority] = useState<number | null>(null)
  const [saving, setSaving] = useState(false)

  const statusFor = (id?: number) => vrrpStatus.find((s) => s.id === id)
  const ready = !!localIface && !!friendIface && vrid !== null && vips.length > 0

  const addInstance = async () => {
    setSaving(true)
    try {
      await api.apiFriendsNameVrrpPost({ name: friendName, TypesConfigureVRRPRequest: {
        local_interface: localIface,
        friend_interface: friendIface,
        vrid: vrid ?? 0,
        vips,
        ...(priority ? { priority } : {}),
      } })
      toast.success('VRRP configured and applied on both sides')
      setVrid(null); setVips([]); setPriority(null)
      reload()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setSaving(false)
    }
  }

  const removeInstance = async (_ifn: string, id?: number) => {
    const updated = JSON.parse(JSON.stringify(ha)) as UpdatedShape
    updated.vrrp = (updated.vrrp ?? []).filter((v) => !(v.id === id && v.friend === friendName))
    if (updated.vrrp.length === 0) delete updated.vrrp
    setSaving(true)
    try {
      await api.apiConfigSectionPut({ section: 'ha', body: updated })
      toast.success('VRRP instance removed. Apply to take effect')
      reload()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="space-y-6">
      <TableGroup title="VRRP Instances">
        {friendVrrp.length === 0 ? (
          <EmptyState title="No VRRP Instances" message="Configure VRRP below to create a failover group with this friend" />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Name</TableHead>
                <TableHead>Interface</TableHead>
                <TableHead priority={3}>VRID</TableHead>
                <TableHead priority={3}>Priority</TableHead>
                <TableHead priority={2}>Virtual IPs</TableHead>
                <TableHead>State</TableHead>
                <TableHead priority={2}>Master</TableHead>
                <TableHead className="w-10"><span className="sr-only">Actions</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {friendVrrp.map(({ iface: ifn, v }) => {
                const s = statusFor(v.id)
                const menu: MenuSections = [[{ key: 'remove', label: 'Remove', icon: Trash2, destructive: true, disabled: saving, onSelect: () => { void removeInstance(ifn, v.id) } }]]
                return (
                  <TableRow key={`${ifn}-${v.id}`} rowMenu={menu}>
                    <TableCell data-title className="font-medium">{v.name || `${ifn} (VRID ${v.id})`}</TableCell>
                    <TableCell className="font-mono text-xs">{ifn}</TableCell>
                    <TableCell className="tabular-nums">{v.id ?? '-'}</TableCell>
                    <TableCell className="tabular-nums">{v.priority ?? '-'}</TableCell>
                    <TableCell>
                      <div className="flex flex-wrap gap-1">
                        {(v.vips ?? []).map((vip) => <Badge key={vip} variant="neutral" className="font-mono">{vip}</Badge>)}
                      </div>
                    </TableCell>
                    <TableCell>{s ? <StateChip state={s.state} /> : '-'}</TableCell>
                    <TableCell className="font-mono text-xs text-muted-foreground">{s?.master_ip || '-'}</TableCell>
                    <TableCell data-wide className="text-right">
                      <MenuButton label={`Actions for ${v.name || ifn}`} sections={menu} align="end">
                        <Ellipsis className="h-4 w-4" />
                      </MenuButton>
                    </TableCell>
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        )}
      </TableGroup>

      {!cfg ? <LoadingState error={cfgError} onRetry={() => reload(true)} /> : (
        <PreferencesGroup
          title="Configure VRRP With This Friend"
          header={(
            <Button variant="suggested" onClick={addInstance} disabled={!ready} busy={saving}>
              Configure &amp; Apply on Both Sides
            </Button>
          )}
        >
          <ComboRow title="Our Interface">
            <Select value={localIface} onValueChange={setLocalIface}>
              <SelectTrigger><SelectValue placeholder="Select interface" /></SelectTrigger>
              <SelectContent>
                {interfaceNames.map((k) => <SelectItem key={k} value={k} className="font-mono">{k}</SelectItem>)}
              </SelectContent>
            </Select>
          </ComboRow>
          <ComboRow title="Friend Interface">
            <Select value={friendIface} onValueChange={setFriendIface}>
              <SelectTrigger><SelectValue placeholder="Select interface" /></SelectTrigger>
              <SelectContent>
                {(friendIfaces ?? []).map((i) => <SelectItem key={i.name} value={i.name} className="font-mono">{i.name}</SelectItem>)}
              </SelectContent>
            </Select>
          </ComboRow>
          <IntegerEntryRow title="VRID" optional min={1} max={255} value={vrid} onValueChange={setVrid} placeholder="51" />
          <IntegerEntryRow title="Priority" optional min={1} max={254} value={priority} onValueChange={setPriority} placeholder="150" />
          <ComboRow title="Virtual IPs">
            <TagInput values={vips} onChange={setVips} placeholder="10.0.0.1/24" mono />
          </ComboRow>
        </PreferencesGroup>
      )}
    </div>
  )
}
