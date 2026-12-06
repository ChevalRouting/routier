import { WireGuardPanel } from '@/components/vpn/WireGuardPanel'
import { PageHeader } from 'cheval-ui'
import { useCallback, useState } from 'react'

export default function Vpn() {
  const [action, setAction] = useState<React.ReactNode>(null)
  const [compactAction, setCompactAction] = useState<React.ReactNode>(null)

  const handleActionChange = useCallback((next: React.ReactNode, compact?: React.ReactNode) => {
    setAction(next)
    setCompactAction(compact ?? null)
  }, [])

  return (
    <div className="space-y-6">
      <PageHeader title="VPN" action={action} compactAction={compactAction ?? undefined} />
      <WireGuardPanel onActionChange={handleActionChange} />
    </div>
  )
}
