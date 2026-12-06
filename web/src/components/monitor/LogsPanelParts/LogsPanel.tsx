import { LOG_SUBTABS, LogSettingsPanel, LogSubTab } from '@/components/monitor/LogsPanel'
import { LiveLogControls, LiveLogView, useLiveLog } from '@/components/monitor/LiveLog'
import { OnActionChange } from '@/components/monitor/shared'
import { Tabs, useTabState } from 'cheval-ui'
import { useEffect } from 'react'

type LogsPanelShape = { onActionChange: OnActionChange }

export function LogsPanel({ onActionChange }: LogsPanelShape) {
  const [activeTab, setActiveTab] = useTabState<LogSubTab>('monitor.logs', 'messages')
  const isLogTab = activeTab === 'messages' || activeTab === 'dmesg'
  const log = useLiveLog(isLogTab ? `/api/logs/stream?source=${activeTab}` : null)
  const { streaming, start, stop, clear } = log

  useEffect(() => {
    onActionChange(isLogTab ? <LiveLogControls streaming={streaming} start={start} stop={stop} clear={clear} /> : null)
  }, [isLogTab, streaming, start, stop, clear, onActionChange])

  return (
    <div className="space-y-4">
      <Tabs tabs={LOG_SUBTABS} active={activeTab} onChange={setActiveTab} variant="pills" />
      {isLogTab ? <LiveLogView log={log} waitingLabel="Waiting for log output…" /> : <LogSettingsPanel />}
    </div>
  )
}
