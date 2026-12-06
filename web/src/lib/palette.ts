
export const PROTO = {
  routier: '#248a3d',
  static: '#34c759',
  ospf: '#af52de',
  ospf6: '#00a39b',
  bgp: '#007aff',
  zebra: '#32ade6',
  kernel: '#8e8e93',
  boot: '#aeaeb2',
  dhcp: '#ff9500',
  dhcpcd: '#ff9500',
  ra: '#30b0c7',
} as const

export const TOPO = {
  bgp: '#007aff',
  static: '#248a3d',
  ospf: '#af52de',
  ospf6: '#00a39b',
  anycast: '#c93400',
  tunnel: '#0071a4',
  wireguard: '#5856d6',
  vrrp: '#d30f45',
  vrf: '#7f6545',
} as const

const FALLBACK = '#8e8e93'

export function protoColor(protocol: string): string {
  const p = protocol.toLowerCase()
  for (const [k, v] of Object.entries(PROTO)) {
    if (p.includes(k)) return v
  }
  return FALLBACK
}

export const STATE = {
  up: 'hsl(var(--success))',
  standby: 'hsl(var(--info))',
  down: 'hsl(var(--danger))',
  warn: 'hsl(var(--warning))',
  unknown: 'hsl(var(--muted-foreground))',
} as const

export const ON_COLOR = '#ffffff'

export const PRIMARY = 'hsl(var(--primary))'

export const PRIMARY_FOREGROUND = 'hsl(var(--primary-foreground))'

export const BORDER = 'hsl(var(--border))'

export const SERIES = {
  cpu: 'hsl(var(--primary))',
  mem: '#af52de',
  rx: 'hsl(var(--primary))',
  tx: 'hsl(var(--success))',
  rtt: 'hsl(var(--primary))',
} as const

export const SERIES_CYCLE = ['#007aff', '#34c759', '#ff9500', '#af52de', '#ff3b30', '#30b0c7', '#5856d6', '#a2845e'] as const

export const VRRP_STATE_COLOR: Record<string, string> = {
  MASTER: STATE.up,
  BACKUP: STATE.standby,
  FAULT: STATE.down,
  UNKNOWN: STATE.unknown,
}

export const OSPF_STATE_COLOR: Record<string, string> = {
  'Full/DR': STATE.up,
  'Full/BDR': STATE.up,
  'Full/Other': STATE.up,
  '2-Way/Other': STATE.warn,
}

const TOPO_PREFIXES: [string, keyof typeof TOPO][] = [
  ['bgp', 'bgp'], ['static', 'static'], ['ospf6', 'ospf6'], ['ospf', 'ospf'], ['anycast', 'anycast'],
  ['tunnel', 'tunnel'], ['wg', 'wireguard'], ['vrrp', 'vrrp'], ['vrf', 'vrf'],
]

export function topoNodeColor(id: string): string {
  return TOPO[TOPO_PREFIXES.find(([prefix]) => id.startsWith(prefix))?.[1] ?? 'static'] ?? FALLBACK
}
