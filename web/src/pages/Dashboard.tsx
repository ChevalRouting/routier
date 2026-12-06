import type { TypesFriendStatus as FriendStatus } from '@/api'
import { ApplyStreamModal } from '@/components/ApplyStreamModal'
import { ProbePanel } from '@/components/ProbePanel'
import { PowerControls } from '@/components/system/PowerControls'
import { SystemOverview } from '@/components/SystemOverview'
import { api } from '@/lib/client'
import { useFetch } from '@/lib/useFetch'
import { Button, EmptyState, PageHeader, Spinner, StatStrip, useMediaQuery, type StatItem } from 'cheval-ui'
import { Activity, CloudOff, GitBranch, Handshake, Lock, Network, Server, Shield, Users } from 'lucide-react'
import { useState } from 'react'
import { plural } from '@/lib/utils'

type RoutingShape = { bgp?: BgpShape }

type BgpShape = { asn?: number; neighbors?: unknown[] }

type VPNShape = { wireguard?: Record<string, unknown> }

type DashboardInterface = { type?: string }

interface Config {
  hostname?: string
  interfaces?: Record<string, DashboardInterface>
  vpn?: VPNShape
  routing?: RoutingShape
  nftables?: unknown[]
  users?: Record<string, unknown>
  services?: Record<string, unknown>
  friends?: unknown[]
}

export default function Dashboard() {
  const { data: config, isLoading, error, reload } = useFetch<Config>(() => api.apiConfigGet() as unknown as Promise<Config>)
  const { data: friendStats } = useFetch<FriendStatus[]>(() => api.apiFriendsStatusGet())
  const [reapplyOpen, setReapplyOpen] = useState(false)
  const phone = useMediaQuery('(max-width: 767px)')

  if (isLoading) return <Spinner />
  if (error) return <EmptyState icon={<CloudOff />} title="Could Not Load the Dashboard" message={error} action={<Button onClick={() => void reload()}>Retry</Button>} />

  const ifaceCount = Object.keys(config?.interfaces ?? {}).length
  const tunnelCount = Object.values(config?.interfaces ?? {}).filter((iface) => iface.type === 'tunnel').length
  const wgCount = Object.keys(config?.vpn?.wireguard ?? {}).length
  const userCount = Object.keys(config?.users ?? {}).length
  const svcCount = Object.keys(config?.services ?? {}).length
  const extraRules = config?.nftables?.length ?? 0
  const friendCount = config?.friends?.length ?? 0
  const friendsAlive = (friendStats ?? []).filter((f) => f.reachable).length
  const bgpCfg = config?.routing?.bgp

  const stats: StatItem[] = [
    { key: 'hostname', label: 'Hostname', icon: Server, to: '/hostname', value: config?.hostname || <span className="text-base font-normal text-muted-foreground">not set</span> },
    { key: 'interfaces', label: 'Interfaces', icon: Network, to: '/interfaces', value: ifaceCount, caption: 'configured' },
    { key: 'tunnels', label: 'Tunnels', icon: GitBranch, to: '/interfaces', value: tunnelCount, caption: 'configured' },
    { key: 'wireguard', label: 'WireGuard', icon: Lock, to: '/vpn', value: wgCount, caption: 'interfaces' },
    { key: 'users', label: 'Users', icon: Users, to: '/users', value: userCount, caption: 'accounts' },
    { key: 'services', label: 'Services', icon: Server, to: '/services', value: svcCount, caption: 'managed' },
    { key: 'firewall', label: 'Firewall Rules', icon: Shield, to: '/firewall', value: extraRules, caption: 'extra rules' },
    ...(friendCount > 0 ? [{ key: 'friends', label: 'Friends', icon: Handshake, to: '/friends', value: `${friendsAlive} / ${friendCount}`, caption: 'alive' }] : []),
    {
      key: 'routing',
      label: 'Routing',
      icon: Activity,
      to: bgpCfg ? '/routing?routing=bgp&routing.bgp=neighbors' : '/routing',
      value: bgpCfg ? `BGP AS${bgpCfg.asn}` : <span className="text-base font-normal text-muted-foreground">no routing</span>,
      caption: bgpCfg ? plural(bgpCfg.neighbors?.length ?? 0, 'neighbor') : undefined,
    },
  ]

  return (
    <div className="flex flex-col gap-5">
      <PageHeader title="Dashboard" action={<PowerControls onReapply={() => setReapplyOpen(true)} />} />

      <ApplyStreamModal open={reapplyOpen} onClose={() => setReapplyOpen(false)} />

      <StatStrip className="order-2 md:order-none" items={phone ? stats.slice(0, 1) : stats} />

      <div className="order-1 md:order-none">
        <SystemOverview trafficHref="/traffic" />
      </div>
      <div className="order-3 md:order-none">
        <ProbePanel />
      </div>
    </div>
  )
}
