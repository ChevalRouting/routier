import type { DhcpStatsResponse as DhcpStats } from '@/api'
import { DhcpLeases, DhcpStatGrid } from '@/components/monitor/DhcpPanel'
import { api, apiRequest } from '@/lib/client'
import { Button, StateChip } from 'cheval-ui'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'

interface DhcpStatusPanelProps {
  onActionChange?: (action: React.ReactNode) => void
}

export function DhcpStatusPanel({ onActionChange }: DhcpStatusPanelProps) {
  const [stats, setStats] = useState<DhcpStats | null>(null)
  const [restarting, setRestarting] = useState(false)

  const load = useCallback(() => api.apiDhcpStatsGet().then(setStats).catch(() => {}), [])

  useEffect(() => {
    let alive = true
    const tick = () => api.apiDhcpStatsGet().then((s) => { if (alive) setStats(s) }).catch(() => {})
    tick()
    const id = setInterval(tick, 10_000)
    return () => { alive = false; clearInterval(id) }
  }, [])

  const running = (stats?.services ?? []).some((s) => s.running)


  useEffect(() => () => onActionChange?.(null), [onActionChange])

  const restart = useCallback(async () => {
    setRestarting(true)
    try {
      await apiRequest('/api/dhcp/restart', { method: 'POST' })
      toast.success('DHCP server restarted')
      await load()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setRestarting(false)
    }
  }, [load])

  useEffect(() => {
    onActionChange?.(<Button disabled={!running} busy={restarting} onClick={() => void restart()}>Restart</Button>)
  }, [onActionChange, running, restarting, restart])

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center gap-3">
        {(stats?.services ?? []).map((s) => (
          <div key={s.service} className="flex items-center gap-1.5">
            <span className="text-xs font-mono text-muted-foreground">{s.service}</span>
            <StateChip state={s.running ? 'RUNNING' : 'STOPPED'} />
          </div>
        ))}
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        <DhcpStatGrid title="IPv4 Statistics" stats={stats?.stats4 ?? null} />
        <DhcpStatGrid title="IPv6 Statistics" stats={stats?.stats6 ?? null} />
      </div>

      <DhcpLeases />
    </div>
  )
}
