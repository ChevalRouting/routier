import type { ConfigNAT64Subnet } from '@/api'
import type { NAT64Subnet } from '@/components/firewall/shared'

export interface NAT64Row extends NAT64Subnet {
  key: string
  name: string
}

export function nat64Rows(subnets: Record<string, ConfigNAT64Subnet>): NAT64Row[] {
  return Object.entries(subnets).map(([name, subnet]) => ({ ...subnet, key: crypto.randomUUID(), name, enabled: !!subnet.enabled, dns64: !!subnet.dns64 }))
}

export function nat64NameError(row: NAT64Row, rows: NAT64Row[]): string | null {
  const name = row.name.trim()
  if (!name) return 'Enter a name'
  if (name.length > 63 || !/^[A-Za-z0-9_](?:[A-Za-z0-9_-]*[A-Za-z0-9_])?$/.test(name)) return 'Use letters, numbers, underscores or hyphens, without a leading or trailing hyphen'
  if (rows.some((other) => other.key !== row.key && other.name.trim() === name)) return 'This name is already in use'
  return null
}

export function nat64DraftError(rows: NAT64Row[]): string | null {
  for (const row of rows) {
    const error = nat64NameError(row, rows)
    if (error) return error
  }
  return null
}

export function nat64Payload(rows: NAT64Row[]): Record<string, NAT64Subnet> {
  return Object.fromEntries(rows.map(({ key: _, name, ...subnet }) => [name.trim(), subnet]))
}
