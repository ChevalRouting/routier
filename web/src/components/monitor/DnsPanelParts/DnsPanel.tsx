import { hitRatio, QueryTool, statOf } from '@/components/monitor/DnsPanel'
import {
  dnsFlush,
  dnsReloadZone,
  dnsRestart,
  dnsStats,
  dnsSummary,
  type DnsStats,
  type DnsSummary
} from '@/lib/dnsApi'
import { Badge, Button, EmptyState, MenuButton, type MenuSections, NoticeBanner, PreferencesGroup, ReloadButton, Row, Spinner, StatStrip, StatusChip, Table, TableActionsCell, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { Ellipsis, Eraser, RefreshCw, RotateCw } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'

interface DnsPanelProps {
  onActionChange?: (action: React.ReactNode, compact?: React.ReactNode) => void
}

export function DnsPanel({ onActionChange }: DnsPanelProps) {
  const [summary, setSummary] = useState<DnsSummary | null>(null)
  const [stats, setStats] = useState<DnsStats | null>(null)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)

  const load = async () => {
    try {
      const [s, st] = await Promise.all([dnsSummary().catch(() => null), dnsStats().catch(() => null)])
      setSummary(s)
      setStats(st)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void load()
    const id = setInterval(() => void load(), 10000)

    return () => clearInterval(id)
  }, [])

  const reload = async (zone: string) => {
    setBusy(true)
    try {
      await dnsReloadZone(zone)
      toast.success(`Reloaded ${zone}`)
      await load()
    } catch (err) {
      toast.error((err as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const flush = async () => {
    setBusy(true)
    try {
      await dnsFlush()
      toast.success('Cache flushed')
    } catch (err) {
      toast.error((err as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const restart = async () => {
    setBusy(true)
    try {
      await dnsRestart()
      toast.success('DNS server restarted')
      await load()
    } catch (err) {
      toast.error((err as Error).message)
    } finally {
      setBusy(false)
    }
  }

  const handlers = useRef({ load, flush, restart })
  handlers.current = { load, flush, restart }
  const running = summary?.overview?.running ?? false

  useEffect(() => {
    onActionChange?.(
      <>
        <ReloadButton onClick={() => void handlers.current.load()} />
        <Button onClick={() => void handlers.current.flush()} disabled={busy || !running}>Flush Cache</Button>
        <Button onClick={() => void handlers.current.restart()} disabled={busy || !running}>Restart</Button>
      </>,
      <MenuButton
        label="DNS Actions"
        align="end"
        sections={[
          [{ key: 'reload', label: 'Reload', icon: RefreshCw, onSelect: () => void handlers.current.load() }],
          [
            { key: 'flush', label: 'Flush Cache', icon: Eraser, disabled: busy || !running, onSelect: () => void handlers.current.flush() },
            { key: 'restart', label: 'Restart', icon: RotateCw, disabled: busy || !running, onSelect: () => void handlers.current.restart() },
          ],
        ]}
      >
        <Ellipsis className="h-5 w-5 text-primary" aria-hidden="true" />
      </MenuButton>,
    )
  }, [onActionChange, busy, running])

  useEffect(() => () => onActionChange?.(null), [onActionChange])

  if (loading) return <Spinner />

  if (!summary) {
    return <EmptyState title="No DNS Server" message="Enable dns.server to run a local name server" />
  }

  const zones = summary.overview?.zones ?? []

  return (
    <div className="space-y-6">
      <StatStrip
        items={[
          { key: 'named', label: 'named', value: running ? 'running' : 'stopped', warn: !running },
          { key: 'mode', label: 'Mode', value: summary.mode },
          { key: 'recursion', label: 'Recursion', value: summary.recurses ? 'enabled' : 'refused' },
          { key: 'port', label: 'Port', value: String(summary.port) },
          { key: 'queries', label: 'Queries', value: String(statOf(stats, 'QUERY')) },
          { key: 'hit', label: 'Cache Hit Ratio', value: hitRatio(stats) },
          { key: 'nxdomain', label: 'NXDOMAIN', value: String(statOf(stats, 'queries resulted in NXDOMAIN')) },
          { key: 'recursed', label: 'Recursion Caused', value: String(statOf(stats, 'queries caused recursion')) },
        ]}
      />

      <PreferencesGroup title="Listening On">
        <Row title="Listen">
          {(summary.overview?.listen ?? []).map((a) => <Badge key={a} variant="neutral" className="font-mono">{a}</Badge>)}
          {(summary.overview?.listen ?? []).length === 0 && <span className="text-xs text-muted-foreground">No listen address resolved</span>}
        </Row>
        {(summary.upstreams ?? []).length > 0 && (
          <Row title="Upstreams">
            {(summary.upstreams ?? []).map((u) => <Badge key={u} variant="neutral" className="font-mono">{u}</Badge>)}
          </Row>
        )}
      </PreferencesGroup>

      <TableGroup title="Authoritative Zones">
        {zones.length === 0 ? (
          <EmptyState title="No Authoritative Zones" />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Zone</TableHead>
                <TableHead priority={2}>Serial</TableHead>
                <TableHead priority={3}>Records</TableHead>
                <TableHead>Answering</TableHead>
                <TableHead className="w-10"><span className="sr-only">Actions</span></TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {zones.map((z) => {
                const menu: MenuSections = [[{ key: 'reload', label: 'Reload Zone', icon: RotateCw, disabled: busy || !running, onSelect: () => { void reload(z.name) } }]]
                return (
                  <TableRow key={z.name} rowMenu={menu}>
                    <TableCell data-title className="font-mono">{z.name}</TableCell>
                    <TableCell className="font-mono text-xs">{z.serial || '-'}</TableCell>
                    <TableCell className="tabular-nums">{(z.records ?? []).length}</TableCell>
                    <TableCell><StatusChip intent={z.answered ? 'success' : 'warning'} label={z.answered ? 'yes' : 'no'} /></TableCell>
                    <TableActionsCell label={`Actions for ${z.name}`} sections={menu} />
                  </TableRow>
                )
              })}
            </TableBody>
          </Table>
        )}
        {zones.some((z) => !z.answered) && running && (
          <NoticeBanner intent="warning">A declared zone that is not answering usually failed to load. Check the named log.</NoticeBanner>
        )}
      </TableGroup>

      <QueryTool />
    </div>
  )
}
