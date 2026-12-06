import type { TypesAnnouncement as Announcement } from '@/api'
import { api } from '@/lib/client'
import { useDataVersion } from '@/lib/dataVersion'
import { useEffect, useState } from 'react'
import { NoticeBanner } from 'cheval-ui'

const DISMISS_KEY = 'routier:dismissed-announcements'

function loadDismissed(): Record<string, number> {
  try { return JSON.parse(localStorage.getItem(DISMISS_KEY) || '{}') as Record<string, number> } catch { return {} }
}

export function AnnouncementBanner() {
  const [items, setItems] = useState<Announcement[]>([])
  const [dismissed, setDismissed] = useState<Record<string, number>>(loadDismissed)
  const { version } = useDataVersion()

  useEffect(() => {
    let active = true
    const load = () => api.apiAnnouncementsActiveGet().then((a) => { if (active) setItems(a ?? []) }).catch(() => {})
    load()
    const id = setInterval(load, 60_000)
    return () => { active = false; clearInterval(id) }
  }, [version])

  const dismiss = (a: Announcement) => {
    const next = { ...dismissed, [a.id]: a.updated_at }
    setDismissed(next)
    try { localStorage.setItem(DISMISS_KEY, JSON.stringify(next)) } catch {  }
  }

  const visible = items.filter((a) => !(a.dismissible && dismissed[a.id] === a.updated_at))
  if (visible.length === 0) return null

  return (
    <>
      {visible.map((a) => (
        <NoticeBanner
          key={a.id}
          intent={a.level ?? 'info'}
          onDismiss={a.dismissible ? () => dismiss(a) : undefined}
        >
          {a.message}
        </NoticeBanner>
      ))}
    </>
  )
}
