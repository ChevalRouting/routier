import type { DhcpLeaseView as DhcpLeaseRow, KeaSubnet } from '@/api'
import { DnsServerSection, LeaseFamily, NO_ZONE, forwardZoneNames, subnetService } from '@/components/monitor/DhcpPanel'
import { api } from '@/lib/client'
import { AlertDialog, Badge, Button, ComboRow, DetailAction, DetailActions, DetailHeader, DetailRow, DetailSection, EmptyState, EntryRow, type MenuSections, NoticeBanner, Pagination, PreferencesGroup, ReloadButton, Row, SearchInput, Segmented, Select, SelectContent, SelectItem, SelectTrigger, SelectValue, Sheet, Spinner, Table, TableActionsCell, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow, usePagination } from 'cheval-ui'
import { Pin, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'

type LeaseDetailShape = {
  lease: DhcpLeaseRow
  subnet?: string
  busy: boolean
  onReserve: () => void
  onClear: () => void
}

function leaseKey(lease: DhcpLeaseRow): string {
  return `${lease.service}-${lease.ip_address}`
}

function leaseClient(lease: DhcpLeaseRow): string {
  return lease.service === 'dhcp6' ? lease.duid : (lease.hw_address || lease.duid || '')
}

function LeaseDetail({ lease, subnet, busy, onReserve, onClear }: LeaseDetailShape) {
  return (
    <>
      <DetailHeader
        subtitle={lease.hostname || undefined}
        status={<Badge variant={lease.reserved ? 'info' : 'neutral'}>{lease.reserved ? 'Reservation' : 'Dynamic'}</Badge>}
      />
      <DetailSection>
        <DetailRow label="Family">{lease.service === 'dhcp6' ? 'IPv6' : 'IPv4'}</DetailRow>
        {subnet && <DetailRow label="Subnet" mono>{subnet}</DetailRow>}
        <DetailRow label={lease.service === 'dhcp6' ? 'DUID' : 'MAC'} mono>{leaseClient(lease) || '-'}</DetailRow>
        {lease.service !== 'dhcp6' && lease.duid && <DetailRow label="DUID" mono>{lease.duid}</DetailRow>}
        <DetailRow label="Hostname">{lease.hostname || '-'}</DetailRow>
        <DetailRow label="Expires">{lease.expire > 0 ? new Date(lease.expire * 1000).toLocaleString() : '-'}</DetailRow>
      </DetailSection>
      <DetailActions>
        {!lease.reserved && <DetailAction icon={<Pin className="h-4 w-4" aria-hidden="true" />} disabled={busy} onClick={onReserve}>Reserve…</DetailAction>}
        <DetailAction destructive icon={<Trash2 className="h-4 w-4" aria-hidden="true" />} disabled={busy} onClick={onClear}>Clear Lease…</DetailAction>
      </DetailActions>
    </>
  )
}

export function DhcpLeases() {
  const [q, setQ] = useState('')
  const [rows, setRows] = useState<DhcpLeaseRow[]>([])
  const [loadError, setLoadError] = useState<string | null>(null)
  const [loading, setLoading] = useState(false)
  const requestID = useRef(0)
  const [subnets, setSubnets] = useState<KeaSubnet[]>([])
  const [family, setFamily] = useState<LeaseFamily>('all')
  const [subnetKey, setSubnetKey] = useState('all')
  const [busy, setBusy] = useState(false)
  const [clearing, setClearing] = useState<string | null>(null)
  const [selectedKey, setSelectedKey] = useState<string | null>(null)
  const [reserving, setReserving] = useState<DhcpLeaseRow | null>(null)
  const [resIP, setResIP] = useState('')
  const [resHostname, setResHostname] = useState('')
  const [zones, setZones] = useState<string[]>([])
  const [resZone, setResZone] = useState(NO_ZONE)
  const [resDnsName, setResDnsName] = useState('')

  const load = useCallback(async (query: string) => {
    const id = ++requestID.current
    setLoading(true)
    try {
      const result = await api.apiDhcpLeasesGet({ q: query || undefined })
      if (id !== requestID.current) return
      setRows(result ?? [])
      setLoadError(null)
    } catch (error) {
      if (id !== requestID.current) return
      setLoadError(error instanceof Error ? error.message : 'Unable to load DHCP leases.')
    } finally {
      if (id === requestID.current) setLoading(false)
    }
  }, [])

  useEffect(() => {
    const requests = requestID
    let stopped = false
    let timer: ReturnType<typeof setTimeout>
    const refresh = async () => {
      await load(q)
      if (!stopped) timer = setTimeout(refresh, 5000)
    }
    timer = setTimeout(refresh, 250)
    return () => {
      stopped = true
      clearTimeout(timer)
      ++requests.current
    }
  }, [q, load])

  useEffect(() => {
    api.apiDhcpSubnetsGet().then((s) => setSubnets(s ?? [])).catch(() => setSubnets([]))
  }, [])

  useEffect(() => {
    api.apiConfigSectionGet({ section: 'dns_server' })
      .then((s) => setZones(forwardZoneNames(s as DnsServerSection | null)))
      .catch(() => setZones([]))
  }, [])

  const changeFamily = (f: LeaseFamily) => {
    setFamily(f)
    if (f !== 'all' && subnetKey !== 'all' && !subnetKey.startsWith(`${f}:`)) setSubnetKey('all')
  }

  const doClear = async (ip: string) => {
    setBusy(true)
    try {
      await api.apiDhcpLeasesClearPost({ DhcpTargetRequest: { target: ip } })
      toast.success(`Cleared lease ${ip}`)
      load(q)
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const openReserve = async (l: DhcpLeaseRow) => {
    setReserving(l)
    setResIP('')
    setResHostname(l.hostname ?? '')
    setResZone(NO_ZONE)
    setResDnsName(l.hostname ?? '')
    try {
      const { status } = await api.apiDhcpFreeIpGet({ target: l.ip_address })
      setResIP(status ?? '')
    } catch {
    }
  }

  const doReserve = async () => {
    if (!reserving) return
    const withZone = resZone !== NO_ZONE
    const dnsName = resDnsName.trim()
    setBusy(true)
    try {
      const { status } = await api.apiDhcpReservationsFromLeasePost({
        DhcpReserveFromLeaseRequest: {
          lease_ip: reserving.ip_address,
          ip: resIP.trim(),
          hostname: resHostname.trim(),
          dns_zone: withZone ? resZone : undefined,
          dns_name: withZone ? dnsName : undefined,
        },
      })
      toast.success(
        withZone
          ? `Reserved ${status} and added ${dnsName}.${resZone}. The client will pick up its new address shortly.`
          : `Reserved ${status}. The client will pick up its new address shortly.`,
      )
      setReserving(null)
      load(q)
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const subnetOptions = subnets.filter((s) => family === 'all' || subnetService(s.subnet) === family)
  const filtered = rows.filter((l) =>
    (family === 'all' || l.service === family) &&
    (subnetKey === 'all' || `${l.service}:${l.subnet_id}` === subnetKey),
  )
  const paged = usePagination(filtered, 15)
  const selected = selectedKey === null ? undefined : rows.find((l) => leaseKey(l) === selectedKey)
  const selectedSubnet = selected && subnets.find((sub) => `${subnetService(sub.subnet)}:${sub.id}` === `${selected.service}:${selected.subnet_id}`)?.subnet

  const reserveSelected = () => { if (!selected) return; setSelectedKey(null); void openReserve(selected) }
  const clearSelected = () => { if (!selected) return; setSelectedKey(null); setClearing(selected.ip_address) }

  const handleConfirm = () => { const ip = clearing; setClearing(null); if (ip) doClear(ip) }

  return (
    <TableGroup
      title={`Active Leases (${filtered.length})`}
      header={
        <>
          <ReloadButton onClick={() => load(q)} loading={loading} />
          <Segmented
            value={family}
            onChange={changeFamily}
            options={[
              { value: 'all', label: 'All' },
              { value: 'dhcp4', label: 'IPv4' },
              { value: 'dhcp6', label: 'IPv6' },
            ]}
          />
          <Select value={subnetKey} onValueChange={setSubnetKey}>
            <SelectTrigger className="w-44" aria-label="Subnet">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">All subnets</SelectItem>
              {subnetOptions.map((s) => {
                const key = `${subnetService(s.subnet)}:${s.id}`
                return <SelectItem key={key} value={key} className="font-mono">{s.subnet}</SelectItem>
              })}
            </SelectContent>
          </Select>
          <SearchInput value={q} onChange={(e) => setQ(e.target.value)} onClear={() => setQ('')} placeholder="Search IP, MAC, DUID, hostname" aria-label="Search leases" className="w-72 max-w-full" />
        </>
      }
    >
        {loadError && <NoticeBanner intent="danger">Unable to refresh leases: {loadError}{rows.length > 0 ? ' Showing the last successful result.' : ''}</NoticeBanner>}
        {filtered.length === 0 && (loadError || loading) ? (
          loading && !loadError ? <Spinner /> : null
        ) : filtered.length === 0 ? (
          q || family !== 'all' || subnetKey !== 'all' ? (
            <EmptyState title="No Results" />
          ) : (
            <EmptyState title="No Active Leases" />
          )
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>IP</TableHead>
                <TableHead priority={2}>MAC / DUID</TableHead>
                <TableHead>Hostname</TableHead>
                <TableHead priority={3}>Type</TableHead>
                <TableHead className="w-10"><span className="sr-only">Actions</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {paged.pageItems.map((l) => {
                const ip = l.ip_address
                const menu: MenuSections = [
                  ...(!l.reserved ? [[{ key: 'reserve', label: 'Reserve…', icon: Pin, disabled: busy, onSelect: () => openReserve(l) }]] : []),
                  [{ key: 'clear', label: 'Clear Lease…', icon: Trash2, destructive: true, disabled: busy, onSelect: () => setClearing(ip) }],
                ]
                return (
                  <TableRow key={leaseKey(l)} openLabel={ip} selected={selectedKey === leaseKey(l)} onClick={() => setSelectedKey(leaseKey(l))} rowMenu={menu}>
                    <TableCell data-title className="font-mono whitespace-nowrap">{ip}</TableCell>
                    <TableCell className="font-mono text-xs whitespace-nowrap">{leaseClient(l)}</TableCell>
                    <TableCell>{l.hostname || <span className="text-muted-foreground">-</span>}</TableCell>
                    <TableCell>
                      <Badge variant={l.reserved ? 'info' : 'neutral'}>
                        {l.reserved ? 'Reservation' : 'Dynamic'}
                      </Badge>
                    </TableCell>
                    <TableActionsCell label={`Actions for ${ip}`} sections={menu} />
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        )}
        <Pagination page={paged.page} totalPages={paged.totalPages} total={paged.total} pageSize={paged.pageSize} onPage={paged.setPage} unit="leases" />
      <Sheet open={selected !== undefined} onClose={() => setSelectedKey(null)} title={selected?.ip_address ?? 'Lease'} inspector dirty={false}>
        {selected && <LeaseDetail lease={selected} subnet={selectedSubnet} busy={busy} onReserve={reserveSelected} onClear={clearSelected} />}
      </Sheet>

      <AlertDialog
        open={clearing !== null}
        busy={busy}
        title={`Clear Lease ${clearing ?? ''}?`}
        confirmLabel="Clear"
        destructive
        onCancel={() => setClearing(null)}
        onConfirm={handleConfirm}
      />

      <Sheet
        open={reserving !== null}
        onClose={() => setReserving(null)}
        title="Reserve Host"
        footer={
          <>
            <Button variant="outline" onClick={() => setReserving(null)} disabled={busy}>Cancel</Button>
            <Button variant="suggested" onClick={doReserve} disabled={resIP.trim() === '' || (resZone !== NO_ZONE && resDnsName.trim() === '')} busy={busy}>Reserve</Button>
          </>
        }
      >
        {reserving && (
          <div className="space-y-6">
            <PreferencesGroup description="Applies the reservation and clears the current lease so the client renews">
              <Row title="Current IP"><span className="break-all font-mono text-sm">{reserving.ip_address}</span></Row>
              <Row title={reserving.service === 'dhcp6' ? 'DUID' : 'MAC'}>
                <span className="break-all font-mono text-sm">{reserving.service === 'dhcp6' ? reserving.duid : (reserving.hw_address || reserving.duid || '-')}</span>
              </Row>
              <EntryRow title="Hostname" value={resHostname} onChange={(e) => setResHostname(e.target.value)} />
              <EntryRow title="Reservation IP" value={resIP} onChange={(e) => setResIP(e.target.value)} className="font-mono" />
            </PreferencesGroup>
            {zones.length > 0 && (
              <PreferencesGroup
                title="DNS Record"
                description={resZone === NO_ZONE
                  ? 'Pick a zone to also create an A or AAAA record, and a PTR when a reverse zone exists'
                  : `Creates ${resDnsName.trim() || 'name'}.${resZone} pointing at the reserved address`}
              >
                <ComboRow title="Zone">
                  <Select value={resZone} onValueChange={setResZone}>
                    <SelectTrigger className="font-mono"><SelectValue /></SelectTrigger>
                    <SelectContent>
                      <SelectItem value={NO_ZONE}>No DNS record</SelectItem>
                      {zones.map((z) => <SelectItem key={z} value={z} className="font-mono">{z}</SelectItem>)}
                    </SelectContent>
                  </Select>
                </ComboRow>
                <EntryRow title="Name" value={resDnsName} onChange={(e) => setResDnsName(e.target.value)} className="font-mono" disabled={resZone === NO_ZONE} />
              </PreferencesGroup>
            )}
          </div>
        )}
      </Sheet>
    </TableGroup>
  )
}
