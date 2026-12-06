import { readEventStream } from '@/lib/eventStream'
import { Button, LogView, StatusChip } from 'cheval-ui'
import { Pause, Play, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'

const MAX_LINES = 2000

function appendLine(lines: string[], line: string): string[] {
  const next = [...lines, line]
  return next.length > MAX_LINES ? next.slice(-MAX_LINES) : next
}

export function useLiveLog(path: string | null) {
  const [lines, setLines] = useState<string[]>([])
  const [streaming, setStreaming] = useState(false)
  const abortRef = useRef<AbortController | null>(null)

  const stop = useCallback(() => {
    abortRef.current?.abort()
    abortRef.current = null
    setStreaming(false)
  }, [])

  const start = useCallback(async () => {
    if (!path) return
    abortRef.current?.abort()
    const controller = new AbortController()
    abortRef.current = controller
    setStreaming(true)
    try {
      await readEventStream(path, controller.signal, (line) => setLines((prev) => appendLine(prev, line)))
    } catch (err: unknown) {
      if (!controller.signal.aborted && err instanceof Error) toast.error(err.message)
    } finally {
      if (abortRef.current === controller) setStreaming(false)
    }
  }, [path])

  useEffect(() => {
    setLines([])
    void start()
    return () => { abortRef.current?.abort() }
  }, [start])

  const clear = useCallback(() => setLines([]), [])

  return { lines, streaming, start, stop, clear }
}

type LiveLogControlsShape = Pick<ReturnType<typeof useLiveLog>, 'streaming' | 'start' | 'stop' | 'clear'>

export function LiveLogControls({ streaming, start, stop, clear }: LiveLogControlsShape) {
  const toggle = () => { if (streaming) stop(); else void start() }

  return (
    <div className="flex items-center gap-2">
      <Button onClick={toggle} className="gap-1.5">
        {streaming ? <Pause className="h-4 w-4" /> : <Play className="h-4 w-4" />}
        {streaming ? 'Pause' : 'Resume'}
      </Button>
      <Button variant="ghost" size="icon" onClick={clear} aria-label="Clear" title="Clear">
        <Trash2 className="h-4 w-4" />
      </Button>
    </div>
  )
}

type LiveLogViewShape = { log: ReturnType<typeof useLiveLog>; waitingLabel: string }

export function LiveLogView({ log, waitingLabel }: LiveLogViewShape) {
  return (
    <div className="space-y-2">
      <div className="flex items-center gap-3 px-4">
        <StatusChip intent={log.streaming ? 'success' : 'neutral'} label={log.streaming ? 'Live' : 'Paused'} pulse={log.streaming} />
        <span className="text-xs text-muted-foreground tabular-nums">{log.lines.length} lines</span>
      </div>
      <LogView lines={log.lines} label="Log output" emptyLabel={log.streaming ? waitingLabel : 'Not streaming'} />
    </div>
  )
}
