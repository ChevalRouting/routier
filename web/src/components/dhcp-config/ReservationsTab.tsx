import { DhcpConfigData, KeaReservation, ReservationRef, SubnetRef, familyKey } from '@/components/dhcp-config/shared'
import { api } from '@/lib/client'
import { Button, ChoiceRow, EmptyState, EntryRow, MenuButton, PreferencesGroup, SearchInput, Select, SelectContent, SelectItem, SelectTrigger, SelectValue, Sheet, Table, TableBody, TableCell, TableHead, TableHeader, TableRow, type MenuSections } from 'cheval-ui'
import { CalendarClock, Ellipsis, Network, SearchX, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

type ReservationsTabShape = {
  cfg: DhcpConfigData
  onChange: (next: DhcpConfigData) => void
  adding: boolean
  onAddingChange: (adding: boolean) => void
}

type OpenRef = { v6: boolean; si: number; ri: number }

type ReservationFormShape = {
  res: KeaReservation
  v6: boolean
  subnet: string
  subnets: SubnetRef[]
  onSubnet: (key: string) => void
  onChange: (patch: Partial<KeaReservation>) => void
  onSuggest: () => void
}

const refKey = (v6: boolean, si: number) => `${v6 ? '6' : '4'}:${si}`

async function suggestAddress(cidr: string): Promise<string | undefined> {
  if (!cidr) { toast.error('Set the subnet first'); return undefined }
  try {
    const { status } = await api.apiDhcpFreeIpGet({ target: cidr })
    return status
  } catch (e) {
    toast.error((e as Error).message)
    return undefined
  }
}

function ReservationForm({ res, v6, subnet, subnets, onSubnet, onChange, onSuggest }: ReservationFormShape) {
  return (
    <PreferencesGroup>
      <ChoiceRow
        title="Subnet"
        value={subnet}
        choices={subnets.map((s) => ({ value: refKey(s.v6, s.si), label: s.cidr }))}
        onChange={onSubnet}
      />
      <EntryRow title="Hostname" value={res.hostname ?? ''} onChange={(e) => onChange({ hostname: e.target.value || undefined })} placeholder="Hostname" />
      <EntryRow
        title={v6 ? 'DUID' : 'MAC Address'}
        value={(v6 ? res.duid : res.hw_address) ?? ''}
        onChange={(e) => onChange(v6 ? { duid: e.target.value || undefined } : { hw_address: e.target.value || undefined })}
        placeholder={v6 ? 'DUID' : 'aa:bb:cc:dd:ee:ff'}
        className="font-mono"
      />
      <EntryRow
        title="Address"
        value={res.ip_address ?? ''}
        onChange={(e) => onChange({ ip_address: e.target.value || undefined })}
        placeholder={v6 ? '2001:db8::5' : '10.0.0.5'}
        className="font-mono"
        suffix={<Button size="sm" onClick={onSuggest} title="Suggest Free Address">Auto</Button>}
      />
    </PreferencesGroup>
  )
}

export function ReservationsTab({ cfg, onChange, adding, onAddingChange }: ReservationsTabShape) {
  const [filter, setFilter] = useState<string>('all')
  const [query, setQuery] = useState('')
  const [open, setOpen] = useState<OpenRef | null>(null)
  const [draft, setDraft] = useState<KeaReservation>({})
  const [draftTarget, setDraftTarget] = useState<string | null>(null)

  const subnets: SubnetRef[] = [
    ...(cfg.subnets4 ?? []).map((s, si) => ({ cidr: s.subnet, v6: false, si })),
    ...(cfg.subnets6 ?? []).map((s, si) => ({ cidr: s.subnet, v6: true, si })),
  ].filter((s) => s.cidr)

  const rows: ReservationRef[] = [
    ...(cfg.subnets4 ?? []).flatMap((s, si) => (s.reservations ?? []).map((res, ri) => ({ cidr: s.subnet, v6: false, si, ri, res }))),
    ...(cfg.subnets6 ?? []).flatMap((s, si) => (s.reservations ?? []).map((res, ri) => ({ cidr: s.subnet, v6: true, si, ri, res }))),
  ]

  const parseRef = (v: string): SubnetRef | undefined => subnets.find((s) => refKey(s.v6, s.si) === v)

  const withReservations = (data: DhcpConfigData, v6: boolean, si: number, next: KeaReservation[] | undefined) => {
    const key = familyKey(v6)
    const arr = (data[key] ?? []).map((s, j) => (j === si ? { ...s, reservations: next && next.length ? next : undefined } : s))
    return { ...data, [key]: arr }
  }

  const patch = (row: ReservationRef, p: Partial<KeaReservation>) => {
    const list = (cfg[familyKey(row.v6)]?.[row.si].reservations ?? []).map((r, j) => (j === row.ri ? { ...r, ...p } : r))
    onChange(withReservations(cfg, row.v6, row.si, list))
  }

  const remove = (row: ReservationRef) => {
    const list = (cfg[familyKey(row.v6)]?.[row.si].reservations ?? []).filter((_, j) => j !== row.ri)
    onChange(withReservations(cfg, row.v6, row.si, list))
    setOpen(null)
  }

  const carry = (res: KeaReservation, v6: boolean): KeaReservation => {
    const carried: KeaReservation = { hostname: res.hostname, ip_address: res.ip_address }
    if (v6) carried.duid = res.duid
    else carried.hw_address = res.hw_address
    return carried
  }

  const move = (row: ReservationRef, target: SubnetRef) => {
    if (target.v6 === row.v6 && target.si === row.si) return
    const cleared = withReservations(cfg, row.v6, row.si, (cfg[familyKey(row.v6)]?.[row.si].reservations ?? []).filter((_, j) => j !== row.ri))
    const list = [...(cleared[familyKey(target.v6)]?.[target.si].reservations ?? []), carry(row.res, target.v6)]
    onChange(withReservations(cleared, target.v6, target.si, list))
    setOpen({ v6: target.v6, si: target.si, ri: list.length - 1 })
  }

  const defaultTarget = () => (filter !== 'all' && parseRef(filter) ? filter : subnets[0] ? refKey(subnets[0].v6, subnets[0].si) : null)
  const newTarget = parseRef(draftTarget ?? defaultTarget() ?? '')

  const closeNew = () => { onAddingChange(false); setDraft({}); setDraftTarget(null) }

  const commitNew = () => {
    if (!newTarget) { toast.error('Add a subnet first'); return }
    const list = [...(cfg[familyKey(newTarget.v6)]?.[newTarget.si].reservations ?? []), carry(draft, newTarget.v6)]
    onChange(withReservations(cfg, newTarget.v6, newTarget.si, list))
    closeNew()
  }

  const q = query.trim().toLowerCase()
  const matches = (row: ReservationRef) => {
    if (filter !== 'all' && refKey(row.v6, row.si) !== filter) return false
    if (!q) return true
    const hay = [row.res.hostname, row.res.ip_address, row.res.hw_address, row.res.duid, row.cidr]
      .filter(Boolean).join(' ').toLowerCase()
    return hay.includes(q)
  }
  const visible = rows.filter(matches)
  const current = open ? rows.find((r) => r.v6 === open.v6 && r.si === open.si && r.ri === open.ri) ?? null : null

  const menuFor = (row: ReservationRef): MenuSections => [[{ key: 'remove', label: 'Remove Reservation', icon: Trash2, destructive: true, onSelect: () => remove(row) }]]

  const handleSuggestCurrent = async () => {
    if (!current) return
    const ip = await suggestAddress(current.cidr)
    if (ip !== undefined) patch(current, { ip_address: ip })
  }

  const handleSuggestNew = async () => {
    const ip = await suggestAddress(newTarget?.cidr ?? '')
    if (ip !== undefined) setDraft((d) => ({ ...d, ip_address: ip }))
  }

  return (
    <div className="space-y-3">
      {rows.length > 0 && (
        <div className="flex flex-wrap items-center gap-2">
          <Select value={filter} onValueChange={setFilter}>
            <SelectTrigger aria-label="Subnet Filter" className="w-full sm:w-48">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All subnets</SelectItem>
              {subnets.map((s) => (
                <SelectItem key={refKey(s.v6, s.si)} value={refKey(s.v6, s.si)} className="font-mono">{s.cidr}</SelectItem>
              ))}
            </SelectContent>
          </Select>
          <SearchInput
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            onClear={() => setQuery('')}
            placeholder="Search hostname, IP, MAC, DUID"
            aria-label="Search Reservations"
            className="min-w-[14rem] flex-1"
          />
        </div>
      )}
      {subnets.length === 0 && <EmptyState icon={<Network />} title="No Subnets" />}
      {subnets.length > 0 && rows.length === 0 && <EmptyState icon={<CalendarClock />} title="No Reservations" />}
      {rows.length > 0 && visible.length === 0 && <EmptyState icon={<SearchX />} title="No Results" />}
      {visible.length > 0 && (
        <Table inset>
          <TableHeader>
            <TableRow>
              <TableHead>Hostname</TableHead>
              <TableHead priority={2}>MAC / DUID</TableHead>
              <TableHead>Address</TableHead>
              <TableHead priority={3}>Subnet</TableHead>
              <TableHead className="w-[1%]"><span className="sr-only">Actions</span></TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {visible.map((row) => {
              const name = row.res.hostname || row.res.ip_address || 'Reservation'
              return (
                <TableRow
                  key={`${refKey(row.v6, row.si)}-${row.ri}`}
                  onClick={() => setOpen({ v6: row.v6, si: row.si, ri: row.ri })}
                  openLabel={name}
                  rowMenu={menuFor(row)}
                >
                  <TableCell className="break-words">{row.res.hostname || <span className="text-muted-foreground">-</span>}</TableCell>
                  <TableCell className="font-mono">{(row.v6 ? row.res.duid : row.res.hw_address) || <span className="text-muted-foreground">-</span>}</TableCell>
                  <TableCell className="font-mono">{row.res.ip_address || <span className="text-muted-foreground">-</span>}</TableCell>
                  <TableCell className="font-mono text-muted-foreground">{row.cidr}</TableCell>
                  <TableCell className="w-[1%] whitespace-nowrap text-right">
                    <MenuButton label={`Actions for ${name}`} tooltip="Actions" sections={menuFor(row)} align="end">
                      <Ellipsis className="h-4 w-4" aria-hidden="true" />
                    </MenuButton>
                  </TableCell>
                </TableRow>
              )
            })}
          </TableBody>
        </Table>
      )}

      <Sheet
        open={current !== null}
        onClose={() => setOpen(null)}
        dirty={false}
        title={current?.res.hostname || current?.res.ip_address || 'Reservation'}
        footer={current ? <Button variant="destructive" onClick={() => remove(current)}>Remove Reservation</Button> : undefined}
      >
        {current && (
          <ReservationForm
            res={current.res}
            v6={current.v6}
            subnet={refKey(current.v6, current.si)}
            subnets={subnets}
            onSubnet={(v) => { const t = parseRef(v); if (t) move(current, t) }}
            onChange={(p) => patch(current, p)}
            onSuggest={handleSuggestCurrent}
          />
        )}
      </Sheet>

      <Sheet
        open={adding}
        onClose={closeNew}
        title="New Reservation"
        footer={(
          <>
            <Button onClick={closeNew}>Cancel</Button>
            <Button variant="suggested" onClick={commitNew} disabled={!newTarget}>Add Reservation</Button>
          </>
        )}
      >
        {adding && newTarget && (
          <ReservationForm
            res={draft}
            v6={newTarget.v6}
            subnet={refKey(newTarget.v6, newTarget.si)}
            subnets={subnets}
            onSubnet={setDraftTarget}
            onChange={(p) => setDraft((d) => ({ ...d, ...p }))}
            onSuggest={handleSuggestNew}
          />
        )}
      </Sheet>
    </div>
  )
}
