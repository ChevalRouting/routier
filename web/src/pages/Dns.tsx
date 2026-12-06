import { useHasParam } from '@/lib/useHasParam'
import { DraftControls } from '@/components/DraftControls'
import { DdnsPanel } from '@/components/monitor/DdnsPanel'
import { DnsPanel } from '@/components/monitor/DnsPanel'
import { DnsQueriesPanel } from '@/components/monitor/DnsQueriesPanel'
import { api } from '@/lib/client'
import { useDataRefresh } from '@/lib/dataVersion'
import { useFetch } from '@/lib/useFetch'
import { usePageSave } from '@/lib/usePageSave'
import { ZoneList } from '@/components/dns-config/ZoneList'
import {
  CacheSettings,
  ResolverSettings,
  type DnsServerData, type IfaceData,
} from '@/pages/DnsConfig'
import { PageHeader, SectionNav, Spinner, useTabState } from 'cheval-ui'
import { useCallback, useEffect, useState } from 'react'

type DnsPageShape2 = { vrrp?: VrrpShape2[] }

type VrrpShape2 = { interface: string; vips?: string[] }

type DnsPageShape = { vrrp?: VrrpShape[] }

type VrrpShape = { interface: string; vips?: string[] }


export default function DnsPage() {
  const { data, isLoading, reload } = useFetch<DnsServerData | null>(() => api.apiConfigSectionGet({ section: 'dns_server' }) as Promise<DnsServerData | null>)
  const { data: ifaces } = useFetch<Record<string, IfaceData>>(() => api.apiConfigSectionGet({ section: 'interfaces' }) as Promise<Record<string, IfaceData>>)
  const { data: ha } = useFetch<DnsPageShape2>(() => api.apiConfigSectionGet({ section: 'ha' }) as Promise<DnsPageShape>)
  const [cfg, setCfg] = useState<DnsServerData>({})
  const [initialized, setInitialized] = useState(false)
  const [section, setSection] = useTabState<string>('dns', 'overview')
  const deepLinked = useHasParam('dns')
  const { isDirty, markDirty, save, saving, reset } = usePageSave('dns_server')
  const [zoneAction, setZoneAction] = useState<React.ReactNode>(null)
  const [zoneCompact, setZoneCompact] = useState<React.ReactNode>(null)
  const [overviewAction, setOverviewAction] = useState<React.ReactNode>(null)
  const [overviewCompact, setOverviewCompact] = useState<React.ReactNode>(null)
  const handleOverviewAction = useCallback((next: React.ReactNode, compact?: React.ReactNode) => {
    setOverviewAction(next)
    setOverviewCompact(compact ?? null)
  }, [])
  const handleZoneAction = useCallback((next: React.ReactNode, compact?: React.ReactNode) => {
    setZoneAction(next)
    setZoneCompact(compact ?? null)
  }, [])
  useDataRefresh(() => setInitialized(false))

  useEffect(() => {
    if (!isLoading && !initialized) {
      setCfg(data ?? {})
      setInitialized(true)
    }
  }, [isLoading, initialized, data])

  if (isLoading) return <Spinner />

  const update = (next: DnsServerData) => { setCfg(next); markDirty() }
  const set = <K extends keyof DnsServerData>(k: K, v: DnsServerData[K]) => update({ ...cfg, [k]: v })

  const ifaceNames = Object.keys(ifaces ?? {})

  const vrrpIfaces = (ha?.vrrp ?? [])
    .filter((v) => (v.vips ?? []).length > 0)
    .map((v) => v.interface)

  const zones = cfg.zones ?? []

  const items = [
    { key: 'overview', label: 'Overview' },
    { key: 'queries', label: 'Live Queries' },
    { key: 'ddns', label: 'Dynamic DNS' },
    { key: 'resolver', label: 'Resolver' },
    { key: 'cache', label: 'Cache' },
    { key: 'zones', label: 'Zones', badge: zones.length || undefined },
  ]

  const sections = ['queries', 'ddns', 'resolver', 'cache', 'zones']
  const active = sections.includes(section) ? section : 'overview'

  const handleCancel = () => { setInitialized(false); reset(); reload(true) }

  return (
    <div className="space-y-6">
      <DraftControls isDirty={isDirty} saving={saving} onClick={() => save(cfg)} onCancel={handleCancel} />
      <PageHeader
        title="DNS"
        action={(active === 'zones' ? zoneAction : active === 'overview' ? overviewAction : null) ?? undefined}
        compactAction={(active === 'zones' ? zoneCompact : active === 'overview' ? overviewCompact : null) ?? undefined}
      />
      <SectionNav items={items} active={active} onChange={setSection} initiallyEntered={deepLinked}>
        {active === 'overview' && <DnsPanel onActionChange={handleOverviewAction} />}
        {active === 'queries' && <DnsQueriesPanel />}
        {active === 'ddns' && <DdnsPanel />}
        {active === 'resolver' && <div className="max-w-3xl"><ResolverSettings cfg={cfg} set={set} ifaces={ifaces ?? {}} ifaceNames={ifaceNames} vrrpIfaces={vrrpIfaces} /></div>}
        {active === 'cache' && <div className="max-w-3xl"><CacheSettings cfg={cfg} set={set} /></div>}
        {active === 'zones' && <ZoneList zones={zones} onChange={(z) => set('zones', z.length ? z : undefined)} onActionChange={handleZoneAction} />}
      </SectionNav>
    </div>
  )
}
