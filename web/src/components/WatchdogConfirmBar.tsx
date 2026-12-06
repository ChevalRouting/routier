import { api } from '@/lib/client'
import { Button, NoticeBanner } from 'cheval-ui'
import { useEffect, useRef, useState } from 'react'
import { toast } from 'sonner'

type WatchdogConfirmBarShape = {
  pollKey?: number
  onKept?: () => void
  onRolledBack?: () => void
  onPendingChange?: (pending: boolean) => void
}

type Done = 'kept' | 'gone' | null

export function WatchdogConfirmBar({
  pollKey = 0,
  onKept,
  onRolledBack,
  onPendingChange,
}: WatchdogConfirmBarShape) {
  const [armed, setArmed] = useState(false)
  const [remaining, setRemaining] = useState(0)
  const [done, setDone] = useState<Done>(null)
  const [error, setError] = useState<string | null>(null)
  const [confirming, setConfirming] = useState(false)
  const wasPending = useRef(false)
  const confirmationVersion = useRef(0)
  const onClosed = useRef(onRolledBack)
  onClosed.current = onRolledBack
  const onPending = useRef(onPendingChange)
  onPending.current = onPendingChange

  useEffect(() => {
    let cancelled = false
    let fetching = false
    const check = async () => {
      if (fetching) return
      fetching = true
      const version = confirmationVersion.current
      try {
        const p = await api.apiApplyPendingGet()
        if (cancelled || version !== confirmationVersion.current) return
        setError(null)
        setArmed(p.pending)
        onPending.current?.(p.pending)
        if (p.pending) {
          wasPending.current = true
          setDone(null)
          setRemaining(p.remaining ?? 60)
        } else if (wasPending.current) {
          wasPending.current = false
          setDone('gone')
          onClosed.current?.()
        }
      } catch (err: unknown) {
        if (!cancelled && version === confirmationVersion.current) setError((err as Error).message || 'Could not check confirmation status; retrying…')
      } finally { fetching = false }
    }
    void check()
    const interval = setInterval(() => { void check() }, 3000)
    return () => { cancelled = true; clearInterval(interval) }
  }, [pollKey])

  useEffect(() => {
    if (!armed || done) return
    if (remaining <= 0) return
    const id = setTimeout(() => setRemaining((r) => r - 1), 1000)
    return () => clearTimeout(id)
  }, [armed, remaining, done, onRolledBack])

  if ((!armed || done) && !error) return null

  const keep = async () => {
    setConfirming(true)
    try {
      await api.apiApplyConfirmPost()
      confirmationVersion.current += 1
      wasPending.current = false
      setDone('kept')
      setArmed(false)
      onPending.current?.(false)
      setError(null)
      toast.success('Changes kept.')
      onKept?.()
    } catch (err: unknown) {
      setError((err as Error).message || 'Could not confirm changes. Please retry.')
    } finally { setConfirming(false) }
  }

  return (
    <NoticeBanner
      intent="warning"
      title={armed ? <span className="tabular-nums">Rolling back in {remaining}s</span> : 'Checking apply confirmation'}
      actions={armed && <Button variant="suggested" onClick={keep} busy={confirming}>Keep Changes</Button>}
    >
      {error}
    </NoticeBanner>
  )
}
