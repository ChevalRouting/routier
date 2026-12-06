import { readEventStream } from '@/lib/eventStream'
import { Button, StatusChip } from 'cheval-ui'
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
      <Button variant="outline" onClick={toggle} className="gap-1.5">
        {streaming ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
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
  const [autoScroll, setAutoScroll] = useState(true)
  const scrollBoxRef = useRef<HTMLDivElement>(null)

  const stickToBottom = () => {
    const el = scrollBoxRef.current
    if (el) el.scrollTop = el.scrollHeight
  }

  useEffect(() => {
    if (autoScroll) stickToBottom()
  }, [log.lines, autoScroll])

  const handleScroll = () => {
    const el = scrollBoxRef.current
    if (el) setAutoScroll(el.scrollHeight - el.scrollTop - el.clientHeight < 32)
  }

  const jumpToEnd = () => {
    setAutoScroll(true)
    stickToBottom()
  }

  return (
    <div className="space-y-2">
      <div className="flex items-center gap-3 px-1">
        <StatusChip intent={log.streaming ? 'success' : 'neutral'} label={log.streaming ? 'Live' : 'Paused'} pulse={log.streaming} />
        <span className="text-xs text-muted-foreground">{log.lines.length} lines</span>
      </div>
      <div className="relative">
      <div ref={scrollBoxRef} onScroll={handleScroll} className="h-[32rem] overflow-auto rounded-[var(--radius-control)] border border-field-border bg-field p-3 font-mono text-xs text-foreground">
        {log.lines.length === 0
          ? <span className="text-muted-foreground">{log.streaming ? waitingLabel : 'Not streaming'}</span>
          : log.lines.map((line, i) => <div key={i}>{line}</div>)}
      </div>
      {!autoScroll && log.lines.length > 0 && (
        <Button size="sm" variant="secondary" onClick={jumpToEnd} className="absolute bottom-3 right-5">Jump to End</Button>
      )}
      </div>
    </div>
  )
}
