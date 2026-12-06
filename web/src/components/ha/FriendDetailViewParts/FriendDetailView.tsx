import type {
  TypesFriendInfo as FriendInfo
} from '@/api'
import { ConfigSections } from '@/components/ConfigView'
import { TunnelDialog, WireguardDialog } from '@/components/ha/dialogs'
import { ConntrackTab, LoadingState, Tab, TABS, TunInstance, TunTable, VrrpTab, WgInstance, WgTable } from '@/components/ha/FriendDetailView'
import { api } from '@/lib/client'
import { useFetch } from '@/lib/useFetch'
import { Button, Card, DetailRow, DetailSection, EmptyState, NoticeBanner, PageHeader, SectionNav, Spinner, StatusChip, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { Network } from 'lucide-react'
import { useState } from 'react'
import { useLocation } from 'react-router-dom'
import { toast } from 'sonner'
import { plural } from '@/lib/utils'

type FriendDetailViewShape = { name: string }

export function FriendDetailView({ name }: FriendDetailViewShape) {
  const { pathname } = useLocation()
  const [tab, setTab] = useState<Tab>('overview')
  const [checking, setChecking] = useState(false)
  const [pairing, setPairing] = useState(false)
  const [wgOpen, setWgOpen] = useState(false)
  const [tunOpen, setTunOpen] = useState(false)

  const cache = useFetch(() => api.apiFriendsNameCacheGet({ name }))
  const nft = useFetch(() => api.apiFriendsNameNftablesGet({ name }))
  const cfg = useFetch(() => api.apiFriendsNameConfigGet({ name }))
  const local = useFetch(() => api.apiConfigGet() as unknown as Promise<Record<string, unknown>>)
  const ha = useFetch(() => api.apiHaStatusGet())
  const friends = useFetch(() => api.apiFriendsGet())

  const info = friends.data?.find((f) => f.name === name)
  const paired = info?.paired
  const st = cache.data?.status
  const loading =
    (cache.isLoading && !cache.data) ||
    (nft.isLoading && !nft.data) ||
    (cfg.isLoading && !cfg.data)

  function reloadAll() {
    cache.reload(); nft.reload(); cfg.reload(); local.reload(); ha.reload(); friends.reload()
  }

  async function check() {
    setChecking(true)
    try {
      const res = await api.apiFriendsNameCheckPost({ name })
      if (res.reachable) toast.success(`${name} reachable (${res.rtt_ms ?? 0} ms)`)
      else toast.error(res.last_error || `${name} unreachable`)
      reloadAll()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setChecking(false)
    }
  }

  async function pair() {
    setPairing(true)
    try {
      const res = await api.apiFriendsNamePairPost({ name, TypesVerifyFriendRequest: { fingerprint: info?.fingerprint } })
      if (res.paired) toast.success(`Paired with ${name}: encryption established`)
      else toast.error(`Pairing with ${name} did not complete`)
      reloadAll()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setPairing(false)
    }
  }

  const cd = ha.data?.conntrackd

  const handleDone2 = () => { cache.reload(); nft.reload(); cfg.reload(); local.reload(); ha.reload() }

  const handleDone = () => { cache.reload(); nft.reload(); cfg.reload(); local.reload(); ha.reload() }

  return (
    <div className="space-y-6">
      <PageHeader
        title={`Friend: ${name}`}
        description={st?.hostname}
        back={{ to: pathname, label: 'Friends', history: true }}
        action={
          <div className="flex items-center gap-2">
            {paired === false && (
              <Button variant="outline" onClick={pair} busy={pairing}>Verify &amp; Pair</Button>
            )}
            <Button variant="outline" onClick={check} busy={checking}>Check Now</Button>
          </div>
        }
      />

      {wgOpen && (
        <WireguardDialog
          friend={{ name } as FriendInfo}
          onClose={() => setWgOpen(false)}
          onDone={handleDone}
        />
      )}

      {tunOpen && (
        <TunnelDialog
          friend={{ name } as FriendInfo}
          onClose={() => setTunOpen(false)}
          onDone={handleDone2}
        />
      )}

      {loading ? (
        <Spinner />
      ) : (
        <SectionNav items={TABS} active={tab} onChange={setTab}>
          {tab === 'overview' && (
            <div className="space-y-6">
              <div className="grid gap-6 lg:grid-cols-2">
                <DetailSection title="Status">
                  <DetailRow label="Reachable">
                    <StatusChip intent={st?.reachable ? 'success' : 'danger'} label={st?.reachable ? 'Reachable' : 'Unreachable'} />
                  </DetailRow>
                  <DetailRow label="Routier Version">{st?.version ?? '-'}</DetailRow>
                  <DetailRow label="OS">{st?.os ?? '-'}</DetailRow>
                  <DetailRow label="RTT">{st?.rtt_ms != null ? `${st.rtt_ms} ms` : '-'}</DetailRow>
                  <DetailRow label="Last Seen">{st?.last_seen ?? '-'}</DetailRow>
                  <DetailRow label="Identity Match">{st ? (st.identity_match ? 'yes' : 'no') : '-'}</DetailRow>
                  <DetailRow label="Encryption">
                    {paired == null ? '-' : <StatusChip intent={paired ? 'success' : 'warning'} label={paired ? 'Paired' : 'Not Paired'} />}
                  </DetailRow>
                  <DetailRow label="Conntrackd">{st ? (st.conntrackd_running ? 'running' : 'no') : '-'}</DetailRow>
                  <DetailRow label="Fingerprint" mono>{st?.fingerprint ?? '-'}</DetailRow>
                  {st?.last_error && <DetailRow label="Last Error"><span className="text-danger">{st.last_error}</span></DetailRow>}
                </DetailSection>

                <DetailSection title="Cached State">
                  <DetailRow label="Summary">
                    {cache.data
                      ? `${plural((cache.data.interfaces ?? []).length, 'cached interface')} · config ${cache.data.config ? 'cached' : 'not cached'}`
                      : '-'}
                  </DetailRow>
                  {(cache.data?.interfaces ?? []).map((i) => (
                    <DetailRow key={i.name} label={i.name} mono>{(i.addresses ?? []).join(', ') || '-'}</DetailRow>
                  ))}
                </DetailSection>
              </div>

              <TableGroup title="Imported nftables Variables">
                {nft.data && nft.data.length > 0 ? (
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>Variable</TableHead>
                        <TableHead>Value</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {nft.data.map((v) => (
                        <TableRow key={v.name}>
                          <TableCell data-title className="font-mono text-xs">${v.name}</TableCell>
                          <TableCell className="font-mono text-xs break-all">{v.value}</TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                ) : (
                  <EmptyState title="No Variables" />
                )}
              </TableGroup>

              <TableGroup title="Config Browser">
                {cfg.data ? (
                  <Card className="p-4">
                    <ConfigSections data={cfg.data as unknown as Record<string, unknown>} defaultOpen={false} />
                  </Card>
                ) : cfg.error ? (
                  <NoticeBanner
                    intent="danger"
                    title={cfg.error}
                    actions={paired === false ? <Button variant="outline" size="sm" onClick={pair} busy={pairing}>Verify &amp; Pair</Button> : undefined}
                  >
                    {paired === false ? 'This friend isn\'t paired yet, so its config can\'t be decrypted. Validate its fingerprint and pair to establish encryption.' : undefined}
                  </NoticeBanner>
                ) : (
                  <EmptyState title="Empty" />
                )}
              </TableGroup>
            </div>
          )}

          {tab === 'wireguard' && (() => {
            const wg = (local.data?.wireguard ?? {}) as Record<string, WgInstance>
            const common = Object.entries(wg).filter(([, v]) => v?.friend === name)
            return (
              <TableGroup
                title="WireGuard Tunnels"
                header={<Button variant="outline" onClick={() => setWgOpen(true)} className="gap-1.5"><Network className="h-4 w-4" />Derive Tunnel…</Button>}
              >
                {!local.data ? (
                  <LoadingState error={local.error} onRetry={() => local.reload(true)} />
                ) : common.length === 0 ? (
                  <EmptyState title="No WireGuard Tunnels" message="Derive a tunnel from the friend card to link the two routers" />
                ) : (
                  <WgTable entries={common} />
                )}
              </TableGroup>
            )
          })()}

          {tab === 'tunnel' && (() => {
            const tuns = (local.data?.tunnels ?? {}) as Record<string, TunInstance>
            const common = Object.entries(tuns).filter(([, v]) => v?.friend === name)
            return (
              <TableGroup
                title="Tunnels"
                header={<Button variant="outline" onClick={() => setTunOpen(true)} className="gap-1.5"><Network className="h-4 w-4" />Derive Tunnel…</Button>}
              >
                {!local.data ? (
                  <LoadingState error={local.error} onRetry={() => local.reload(true)} />
                ) : common.length === 0 ? (
                  <EmptyState title="No Tunnels" message="Derive a GRE or IPIP tunnel from the friend card" />
                ) : (
                  <TunTable entries={common} />
                )}
              </TableGroup>
            )
          })()}

          {tab === 'conntrack' && <ConntrackTab friendName={name} cd={cd} />}

          {tab === 'vrrp' && <VrrpTab friendName={name} vrrpStatus={ha.data?.vrrp ?? []} />}
        </SectionNav>
      )}
    </div>
  )
}
