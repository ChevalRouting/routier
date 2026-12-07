import type { TypesBGPPeerSummary as BGPPeerSummary, TypesStatsResponse as StatsResponse } from '@/api'
import { BGPPeerGroup, BGPPeerHealth, groupBGPPeers, peerHealth } from '@/components/routing/overview/bgpPeers'
import { BGPNeighbor, RoutingConfig, WgIface } from '@/components/routing/overview/types'
import { api } from '@/lib/client'
import { CodeBlock } from '@/components/ui/CodeBlock'
import { DetailHeader, DetailRow, DetailSection, EmptyState, ReloadButton, Sheet, Spinner, StateChip, StatStrip, StatusChip, type StatusIntent, TableGroup } from 'cheval-ui'
import { useCallback, useEffect, useState } from 'react'
import { BGPSessionTable } from './BGPSessionTable'
import { OnActionChange } from './shared'

type BGPPanelShape = { onActionChange: OnActionChange }

function sessionNeighbors(peers: BGPPeerSummary[], configured: BGPNeighbor[]): BGPNeighbor[] {
  const byAddress = new Map(configured.map((n) => [n.address.split('%')[0], n]))
  return peers.map((p) => byAddress.get(p.address.split('%')[0]) ?? { address: p.address, remote_asn: p.asn, description: p.description })
}

function groupSummary(group: BGPPeerGroup): string {
  const asns = group.asns.map((a) => `AS${a}`).join(', ')
  const links = group.ifaces.length > 1 ? `${group.ifaces.length} tunnels` : group.ifaces[0]
  return [asns, links].filter(Boolean).join(' · ')
}

function healthIntent(health: BGPPeerHealth): StatusIntent {
  if (!health.known) return 'neutral'
  if (health.up === health.total) return 'success'
  return health.up === 0 ? 'danger' : 'warning'
}

export function BGPPanel({ onActionChange }: BGPPanelShape) {
  const [bgp, setBgp] = useState<StatsResponse['bgp'] | null>(null)
  const [loading, setLoading] = useState(true)
  const [selected, setSelected] = useState<string | null>(null)
  const [detail, setDetail] = useState('')
  const [detailLoading, setDetailLoading] = useState(false)
  const [neighbors, setNeighbors] = useState<BGPNeighbor[]>([])
  const [wireguard, setWireguard] = useState<Record<string, WgIface>>({})

  useEffect(() => {
    api.apiConfigSectionGet({ section: 'routing' })
      .then((r) => setNeighbors((r as RoutingConfig).bgp?.neighbors ?? []))
      .catch(() => {})
    api.apiConfigSectionGet({ section: 'vpn.wireguard' })
      .then((w) => setWireguard((w as Record<string, WgIface>) ?? {}))
      .catch(() => {})
  }, [])

  useEffect(() => {
    if (selected === null) return
    setDetailLoading(true)
    setDetail('')
    api.apiRoutingBgpNeighborGet({ address: selected })
      .then((out) => setDetail(typeof out === 'string' ? out : ''))
      .catch(() => setDetail('Failed to load neighbor detail.'))
      .finally(() => setDetailLoading(false))
  }, [selected])

  const refresh = useCallback(async () => {
    try {
      const s = await api.apiStatsGet()
      setBgp(s.bgp ?? null)
    } catch {}
    finally { setLoading(false) }
  }, [])

  useEffect(() => { refresh(); const id = setInterval(refresh, 5000); return () => clearInterval(id) }, [refresh])

  useEffect(() => {
    onActionChange(<ReloadButton onClick={refresh} loading={loading} />)
  }, [loading, refresh, onActionChange])

  if (loading) return <Spinner />

  const peers = bgp?.peers ?? []
  if (!bgp || peers.length === 0) {
    return <EmptyState title="No BGP Data" message="Enable BGP under Routing" />
  }

  const established = peers.filter((p) => p.state === 'Established').length
  const groups = groupBGPPeers(sessionNeighbors(peers, neighbors), wireguard, peers)
  const routers = groups.filter((g) => g.sessions.length > 1)
  const others = groups.filter((g) => g.sessions.length === 1).flatMap((g) => g.sessions)
  const selectedPeer = selected === null ? undefined : peers.find((p) => p.address.split('%')[0] === selected.split('%')[0])

  return (
    <div className="space-y-6">
      <StatStrip
        className="grid-cols-1"
        columns={3}
        items={[
          { key: 'asn', label: 'Local AS', value: <span className="font-mono">{bgp.local_asn}</span> },
          { key: 'router-id', label: 'Router ID', value: <span className="font-mono">{bgp.router_id}</span> },
          { key: 'sessions', label: 'Sessions', value: `${established}/${peers.length} up`, warn: established < peers.length },
        ]}
      />

      {routers.map((group) => {
        const health = peerHealth(group)
        return (
          <TableGroup key={group.id} title={group.name} description={groupSummary(group)} header={<StatusChip intent={healthIntent(health)} label={`${health.up}/${health.total} up`} />}>
            <BGPSessionTable sessions={group.sessions} showInterface={group.ifaces.length > 0} onSelect={setSelected} />
          </TableGroup>
        )
      })}

      {others.length > 0 && (
        <TableGroup title={routers.length > 0 ? 'Other Neighbors' : undefined}>
          <BGPSessionTable sessions={others} showInterface={others.some((o) => o.iface)} onSelect={setSelected} />
        </TableGroup>
      )}

      <Sheet open={selected !== null} onClose={() => setSelected(null)} title={selected ?? 'BGP Neighbor'} inspector dirty={false}>
        {selected !== null && (
          <>
            <DetailHeader subtitle={selectedPeer?.description} status={selectedPeer && <StateChip state={selectedPeer.state} />} />
            {selectedPeer && (
              <DetailSection>
                <DetailRow label="Remote AS" mono>AS{selectedPeer.asn}</DetailRow>
                <DetailRow label="Uptime" mono>{selectedPeer.uptime || '-'}</DetailRow>
                <DetailRow label="Prefixes Received">{selectedPeer.prefixes}</DetailRow>
                <DetailRow label="Messages">{selectedPeer.msg_rcvd} received, {selectedPeer.msg_sent} sent</DetailRow>
              </DetailSection>
            )}
            <DetailSection title="Neighbor Output">
              {detailLoading ? <Spinner /> : <CodeBlock className="rounded-none bg-transparent [box-shadow:none]">{detail || 'No output.'}</CodeBlock>}
            </DetailSection>
          </>
        )}
      </Sheet>
    </div>
  )
}
