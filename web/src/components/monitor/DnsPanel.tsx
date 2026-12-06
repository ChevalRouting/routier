import {
  type DnsStats
} from '@/lib/dnsApi'

export function statOf(stats: DnsStats | null, name: string): number {
  return (stats?.stats ?? []).find((s) => s.name === name)?.value ?? 0
}

export function hitRatio(stats: DnsStats | null): string {
  const hits = statOf(stats, 'cache hits')
  const misses = statOf(stats, 'cache misses')
  if (hits + misses === 0) return '-'

  return `${Math.round((hits / (hits + misses)) * 100)}%`
}

export { DnsPanel } from './DnsPanelParts/DnsPanel'
export { QueryTool } from './DnsPanelParts/QueryTool'
