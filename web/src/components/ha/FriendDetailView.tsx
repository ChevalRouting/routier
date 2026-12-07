import { ValueNode } from '@/components/ConfigView'
import { Button, EmptyState, Sheet, Spinner, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { useState } from 'react'

type TABSShape = { key: Tab; label: string }

type LoadingStateShape = { error: string | null; onRetry: () => void }

type WgTableShape = { entries: [string, WgInstance][] }

type TunTableShape = { entries: [string, TunInstance][] }

type ConfigSheetShape = { name: string | null; value: unknown; onClose: () => void }

export function LoadingState({ error, onRetry }: LoadingStateShape) {
  if (!error) return <Spinner />
  return (
    <EmptyState
      title="Could Not Load Configuration"
      message={error}
      action={<Button variant="outline" onClick={onRetry}>Retry</Button>}
    />
  )
}

export type Tab = 'overview' | 'wireguard' | 'tunnel' | 'conntrack' | 'vrrp'
export const TABS: TABSShape[] = [
  { key: 'overview',  label: 'Overview' },
  { key: 'wireguard', label: 'WireGuard' },
  { key: 'tunnel',    label: 'Tunnel' },
  { key: 'conntrack', label: 'Conntrack' },
  { key: 'vrrp',      label: 'VRRP' },
]

export interface WgPeer { name?: string; public_key?: string; endpoint?: string; allowed_ips?: string[]; keepalive?: number }
export interface WgInstance {
  friend?: string
  listen_port?: number
  addresses?: string[]
  table?: string
  mtu?: number
  peers?: WgPeer[]
}

function ConfigSheet({ name, value, onClose }: ConfigSheetShape) {
  return (
    <Sheet open={name !== null} onClose={onClose} title={name ?? ''} inspector dirty={false}>
      {name !== null && <ValueNode val={value} depth={1} />}
    </Sheet>
  )
}

function joined(values: (string | undefined)[]): string {
  return values.filter(Boolean).join(', ') || '-'
}

export function WgTable({ entries }: WgTableShape) {
  const [open, setOpen] = useState<string | null>(null)
  return (
    <>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
            <TableHead>Addresses</TableHead>
            <TableHead priority={3}>Listen Port</TableHead>
            <TableHead priority={2}>Peer Endpoint</TableHead>
            <TableHead priority={2}>Allowed IPs</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {entries.map(([name, wg]) => (
            <TableRow key={name} openLabel={name} onClick={() => setOpen(name)}>
              <TableCell data-title className="font-mono">{name}</TableCell>
              <TableCell className="font-mono text-xs">{joined(wg.addresses ?? [])}</TableCell>
              <TableCell className="tabular-nums">{wg.listen_port ?? '-'}</TableCell>
              <TableCell className="font-mono text-xs">{joined((wg.peers ?? []).map((p) => p.endpoint))}</TableCell>
              <TableCell className="font-mono text-xs">{joined((wg.peers ?? []).flatMap((p) => p.allowed_ips ?? []))}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <ConfigSheet name={open} value={entries.find(([n]) => n === open)?.[1]} onClose={() => setOpen(null)} />
    </>
  )
}

export interface TunInstance {
  friend?: string
  mode?: string
  local?: string
  remote?: string
  ttl?: number
  addresses?: string[]
  mtu?: number
}

export function TunTable({ entries }: TunTableShape) {
  const [open, setOpen] = useState<string | null>(null)
  return (
    <>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Name</TableHead>
            <TableHead>Mode</TableHead>
            <TableHead>Addresses</TableHead>
            <TableHead priority={2}>Local</TableHead>
            <TableHead priority={2}>Remote</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {entries.map(([name, tun]) => (
            <TableRow key={name} openLabel={name} onClick={() => setOpen(name)}>
              <TableCell data-title className="font-mono">{name}</TableCell>
              <TableCell>{tun.mode ?? '-'}</TableCell>
              <TableCell className="font-mono text-xs">{joined(tun.addresses ?? [])}</TableCell>
              <TableCell className="font-mono text-xs">{tun.local || '-'}</TableCell>
              <TableCell className="font-mono text-xs">{tun.remote || '-'}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <ConfigSheet name={open} value={entries.find(([n]) => n === open)?.[1]} onClose={() => setOpen(null)} />
    </>
  )
}

export interface VrrpConfigInstance { name?: string; friend?: string; id?: number; interface?: string; vips?: string[]; priority?: number }

export { ConntrackTab } from './FriendDetailViewParts/ConntrackTab'
export { FriendDetailView } from './FriendDetailViewParts/FriendDetailView'
export { VrrpTab } from './FriendDetailViewParts/VrrpTab'
