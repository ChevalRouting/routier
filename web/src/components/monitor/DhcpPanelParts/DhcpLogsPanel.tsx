import { DHCP_LOG_TABS, DhcpLogSource } from '@/components/monitor/DhcpPanel'
import { LiveLogControls, LiveLogView, useLiveLog } from '@/components/monitor/LiveLog'
import { Tabs, useTabState } from 'cheval-ui'
import { useEffect } from 'react'

interface DhcpLogsPanelProps {
  onActionChange?: (action: React.ReactNode) => void
}

export function DhcpLogsPanel({ onActionChange }: DhcpLogsPanelProps) {
  const [source, setSource] = useTabState<DhcpLogSource>('monitor.dhcp.logs', 'kea-dhcp4')
  const log = useLiveLog(`/api/dhcp/leases/stream?source=${encodeURIComponent(source)}`)
  const { streaming, start, stop, clear } = log

  useEffect(() => {
    onActionChange?.(<LiveLogControls streaming={streaming} start={start} stop={stop} clear={clear} />)
  }, [onActionChange, streaming, start, stop, clear])

  useEffect(() => () => onActionChange?.(null), [onActionChange])

  return (
    <div className="space-y-4">
      <Tabs tabs={DHCP_LOG_TABS} active={source} onChange={setSource} variant="pills" />

      <LiveLogView log={log} waitingLabel={`Waiting for ${source} log output…`} />
    </div>
  )
}
