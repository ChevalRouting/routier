import { plural } from '@/lib/utils'
import { EntityRow } from '@/components/ui/EntityRow'
import { Badge, Button, EmptyState, Input, Select, SelectContent, SelectItem, SelectTrigger, SelectValue, Sheet, StatusChip, PreferencesGroup } from 'cheval-ui'
import { Plus, Radio } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'
import { RowMenu } from './RowMenu'
import { useSectionAction } from './sectionAction'
import { InterfaceSheet } from './RadvdTabParts/InterfaceSheet'

type RouteRowShape = {
  route: RADVDRoute
  onChange: (r: RADVDRoute) => void
  onDelete: () => void
}

type RadvdTabShape = {
  radvd: RADVDConfig | null
  onChange: (v: RADVDConfig | null) => void
  onDirty: () => void
  ifaceNames: string[]
}

export interface RADVDPrefix {
  prefix: string
  adv_on_link?: boolean
  adv_autonomous?: boolean
  adv_router_addr?: boolean
  adv_valid_lifetime?: string
  adv_preferred_lifetime?: string
}

export interface RADVDRDNSS {
  servers?: string[]
  lifetime?: number
}

export interface RADVDRoute {
  prefix: string
  lifetime?: number
  preference?: string
}

export interface RADVDInterface {
  adv_send_advert?: boolean
  min_rtr_adv_interval?: number
  max_rtr_adv_interval?: number
  adv_managed_flag?: boolean
  adv_other_config_flag?: boolean
  adv_default_lifetime?: number
  adv_default_preference?: string
  adv_link_mtu?: number
  adv_ra_src_address?: string[]
  prefixes?: RADVDPrefix[]
  rdnss?: RADVDRDNSS
  routes?: RADVDRoute[]
}

export interface RADVDConfig {
  interfaces?: Record<string, RADVDInterface>
}

export const PREFERENCES = ['low', 'medium', 'high']

export function numOrUndef(v: string): number | undefined {
  const n = parseInt(v, 10)
  return isNaN(n) || v === '' ? undefined : n
}

export function RouteRow({
  route,
  onChange,
  onDelete,
}: RouteRowShape) {
  return (
    <div className="flex items-center gap-2">
      <Input
        value={route.prefix}
        onChange={(e) => onChange({ ...route, prefix: e.target.value })}
        placeholder="2001:db8::/48"
        aria-label="Prefix"
        className="min-w-0 flex-1 font-mono"
      />
      <Select value={route.preference ?? '_none'} onValueChange={(v) => onChange({ ...route, preference: v === '_none' ? undefined : v })}>
        <SelectTrigger aria-label="Preference" className="w-32">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="_none">Default</SelectItem>
          {PREFERENCES.map((p) => <SelectItem key={p} value={p}>{p}</SelectItem>)}
        </SelectContent>
      </Select>
      <Input
        value={route.lifetime ?? ''}
        onChange={(e) => onChange({ ...route, lifetime: numOrUndef(e.target.value) })}
        placeholder="lifetime"
        aria-label="Lifetime"
        inputMode="numeric"
        className="w-24 font-mono"
      />
      <RowMenu label="Route Actions" removeLabel="Remove Route" onRemove={onDelete} />
    </div>
  )
}

export const NEW_KEY = '__new__'

export default function RadvdTab({
  radvd,
  onChange,
  onDirty,
  ifaceNames,
}: RadvdTabShape) {
  const [openIface, setOpenIface] = useState<string | null>(null)
  const [pendingName, setPendingName] = useState('')
  const [draftIface, setDraftIface] = useState<RADVDInterface | null>(null)

  const ifaces = radvd?.interfaces ?? {}

  const updateAll = (next: Record<string, RADVDInterface>) => {
    onChange(Object.keys(next).length ? { interfaces: next } : null)
    onDirty()
  }

  const deleteIface = (name: string) => {
    const next = { ...ifaces }
    delete next[name]
    updateAll(next)
    if (openIface === name) setOpenIface(null)
  }

  const handleAddNew = () => {
    setDraftIface({ adv_send_advert: true })
    setPendingName('')
    setOpenIface(NEW_KEY)
  }

  const handleCommitNew = () => {
    const n = pendingName.trim()
    if (!n) { toast.error('Please enter an interface name'); return }
    if (n in ifaces) { toast.error(`Interface "${n}" already exists`); return }
    updateAll({ ...ifaces, [n]: draftIface ?? { adv_send_advert: true } })
    setDraftIface(null)
    setOpenIface(null)
  }

  const handleCloseSheet = () => { setOpenIface(null); setDraftIface(null) }

  const renameIface = (oldName: string, newName: string) => {
    setPendingName(newName)
    const trimmed = newName.trim()
    if (!trimmed || trimmed === oldName || (trimmed in ifaces)) return

    const next: Record<string, RADVDInterface> = {}
    for (const [k, v] of Object.entries(ifaces)) {
      next[k === oldName ? trimmed : k] = v
    }

    updateAll(next)
    setOpenIface(trimmed)
  }

  const openIfaceData = openIface === NEW_KEY ? draftIface : (openIface ? ifaces[openIface] : null)
  const sheetTitle = openIface === NEW_KEY ? 'Add Interface' : (pendingName || openIface || 'Interface')

  const rows = Object.entries(ifaces)
  const isAdding = openIface === NEW_KEY
  const canAdd = !!pendingName.trim() && !(pendingName.trim() in ifaces)

  useSectionAction('Add Interface…', handleAddNew)

  return (
    <div className="space-y-4">
      {rows.length === 0 ? (
        <EmptyState
          icon={<Radio />}
          title="No RADVD Interfaces"
          action={<Button variant="suggested" onClick={handleAddNew}><Plus className="h-4 w-4" aria-hidden="true" />Add Interface…</Button>}
        />
      ) : (
        <PreferencesGroup title="Interfaces">
          {rows.map(([name, iface]) => {
            const prefixCount = iface.prefixes?.length ?? 0
            return (
              <EntityRow key={name} title={name} onOpen={() => { setPendingName(name); setOpenIface(name) }} onRemove={() => deleteIface(name)} removeLabel="Remove Interface">
                <StatusChip intent={iface.adv_send_advert ? 'success' : 'neutral'} label={iface.adv_send_advert ? 'Advertising' : 'Not Advertising'} />
                {prefixCount > 0 && <Badge variant="outline">{plural(prefixCount, 'prefix', 'prefixes')}</Badge>}
                {iface.rdnss?.servers?.length ? <Badge variant="outline">RDNSS</Badge> : null}
                {(iface.routes?.length ?? 0) > 0 && <Badge variant="outline">{plural(iface.routes!.length, 'route')}</Badge>}
              </EntityRow>
            )
          })}
        </PreferencesGroup>
      )}

      <Sheet
        open={openIface !== null}
        onClose={handleCloseSheet}
        title={sheetTitle}
        dirty={isAdding ? undefined : false}
        footer={isAdding && (
          <>
            <Button variant="outline" onClick={handleCloseSheet}>Cancel</Button>
            <Button variant="suggested" onClick={handleCommitNew} disabled={!canAdd}>Add Interface</Button>
          </>
        )}
      >
        {openIface !== null && openIfaceData !== null && (
          <InterfaceSheet
            name={pendingName}
            iface={openIfaceData!}
            ifaceNames={ifaceNames}
            onChangeName={openIface === NEW_KEY ? setPendingName : (n) => renameIface(openIface!, n)}
            onChange={openIface === NEW_KEY ? setDraftIface : (u) => updateAll({ ...ifaces, [openIface!]: u })}
          />
        )}
      </Sheet>
    </div>
  )
}

export { InterfaceSheet } from './RadvdTabParts/InterfaceSheet'
export { PrefixRow } from './RadvdTabParts/PrefixRow'
