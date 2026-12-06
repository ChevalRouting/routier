import { EmptyState, PreferencesGroup, Row, TableGroup } from 'cheval-ui'

type StatsShape2 = { name: string; value: number }

type DhcpStatGridShape = { title: string; stats: StatsShape[] | null }

type StatsShape = { name: string; value: number }

type DHCPLOGTABSShape = { key: DhcpLogSource; label: string }

export const DHCP_KEY_STATS = [
  'declined-addresses',
  'pkt4-received', 'pkt4-ack-sent', 'pkt4-offer-sent',
  'pkt6-received', 'pkt6-reply-sent',
  'cumulative-assigned-addresses', 'cumulative-assigned-nas',
]

export function statValue(stats: StatsShape2[] | null | undefined, name: string): number | undefined {
  return stats?.find((s) => s.name === name)?.value
}

export function DhcpStatGrid({ title, stats }: DhcpStatGridShape) {
  if (!stats || stats.length === 0) {
    return (
      <TableGroup title={title}>
        <EmptyState title="No Statistics" message="Server not running" />
      </TableGroup>
    )
  }
  const shown = DHCP_KEY_STATS.map((n) => ({ n, v: statValue(stats, n) })).filter((x) => x.v !== undefined)
  return (
    <PreferencesGroup title={title}>
      {shown.map(({ n, v }) => (
        <Row key={n} title={<span className="font-mono text-xs">{n}</span>}>
          <span className="font-semibold tabular-nums">{v}</span>
        </Row>
      ))}
    </PreferencesGroup>
  )
}

export type LeaseFamily = 'all' | 'dhcp4' | 'dhcp6'

export const NO_ZONE = '__none__'

export interface DnsZoneOption {
  name: string
  primaries?: string[]
}

export interface DnsServerSection {
  zones?: DnsZoneOption[]
}

export function forwardZoneNames(section: DnsServerSection | null): string[] {
  return (section?.zones ?? [])
    .filter((z) => (z.primaries ?? []).length === 0)
    .map((z) => z.name)
    .filter((n) => n && !n.endsWith('in-addr.arpa') && !n.endsWith('ip6.arpa'))
}

export function subnetService(cidr: string): string {
  return cidr.includes(':') ? 'dhcp6' : 'dhcp4'
}

export type DhcpLogSource = 'kea-dhcp4' | 'kea-dhcp6' | 'kea-dhcp-ddns'
export const DHCP_LOG_TABS: DHCPLOGTABSShape[] = [
  { key: 'kea-dhcp4', label: 'kea-dhcp4' },
  { key: 'kea-dhcp6', label: 'kea-dhcp6' },
  { key: 'kea-dhcp-ddns', label: 'kea-dhcp-ddns' },
]


export { DhcpLeases } from './DhcpPanelParts/DhcpLeases'
export { DhcpLogsPanel } from './DhcpPanelParts/DhcpLogsPanel'
export { DhcpStatusPanel } from './DhcpPanelParts/DhcpStatusPanel'
