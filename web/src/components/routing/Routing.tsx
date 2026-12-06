import { useHasParam } from '@/lib/useHasParam'
import { DraftControls } from '@/components/DraftControls'
import { BFDTab } from '@/components/routing/BFDTab'
import { BGPTab } from '@/components/routing/bgp/BGPTab'
import NatPanel, { type NatSaveState } from '@/components/routing/NatPanel'
import { OSPF6Tab } from '@/components/routing/ospf/OSPF6Tab'
import { OSPFTab } from '@/components/routing/ospf/OSPFTab'
import { PBRTab } from '@/components/routing/PBRTab'
import RadvdTab, { RADVDConfig } from '@/components/routing/RadvdTab'
import { BGP_SECTIONS, newId, OSPF6_SECTIONS, OSPF_SECTIONS, PBR_SECTIONS, Tab, TABS } from '@/components/routing/shared'
import { RouteRow, StaticRoutesTab } from '@/components/routing/StaticRoutesTab'
import {
  BFDProfile,
  BGPConfig,
  defaultBGP, defaultOSPF, defaultOSPF6,
  OSPF6Config,
  OSPFConfig,
  PBRConfig,
  RoutingConfig,
  VRFRouting,
} from '@/components/routing/types'
import { VRFRow, VRFsTab } from '@/components/routing/VRFsTab'
import { SectionAction, SectionActionContext } from '@/components/routing/sectionAction'
import { api } from '@/lib/client'
import { useDataRefresh } from '@/lib/dataVersion'
import { useFetch } from '@/lib/useFetch'
import { usePageSave } from '@/lib/usePageSave'
import { Button, ChoiceRow, MenuButton, type MenuItem, PageHeader, PreferencesGroup, SectionNav, Spinner, useTabState } from 'cheval-ui'
import { Plus } from 'lucide-react'
import React, { useEffect, useState } from 'react'
import { toast } from 'sonner'

type RoutingShape2 = { table: number }

type RoutingShape = { table: number }

type VrfsPayloadShape = { table: number }

function sectionMenu(action: SectionAction): MenuItem[] {
  return (action.items ?? []).map((item) => ({ key: item.key, label: item.label, onSelect: () => action.onSelect?.(item.key) }))
}

export default function Routing() {
  const { data, isLoading } = useFetch<RoutingConfig>(
    () => api.apiConfigSectionGet({ section: 'routing' }) as Promise<RoutingConfig>
  )
  const { data: vrfsData } = useFetch<Record<string, RoutingShape2>>(
    () => api.apiConfigSectionGet({ section: 'vrfs' }) as Promise<Record<string, RoutingShape>>
  )
  const { isDirty, markDirty, reset } = usePageSave('routing')
  const [saving, setSaving] = useState(false)

  const [activeTab, setActiveTab] = useTabState<Tab>('routing', 'static')

  const deepLinked = useHasParam('routing')
  const [initialized, setInitialized] = useState(false)
  const [vrfsInitialized, setVrfsInitialized] = useState(false)
  const [refreshKey, setRefreshKey] = useState(0)
  useDataRefresh(() => { setInitialized(false); setVrfsInitialized(false) })

  const [natState, setNatState] = useState<NatSaveState | null>(null)
  const [staticRows, setStaticRows] = useState<RouteRow[]>([])
  const [bgpEnabled, setBGPEnabled] = useState(false)
  const [bgp, setBGP] = useState<BGPConfig>(defaultBGP())
  const [ospfEnabled, setOSPFEnabled] = useState(false)
  const [ospf, setOSPF] = useState<OSPFConfig>(defaultOSPF())
  const [ospf6Enabled, setOSPF6Enabled] = useState(false)
  const [ospf6, setOSPF6] = useState<OSPF6Config>(defaultOSPF6())
  const [radvd, setRadvd] = useState<RADVDConfig | null>(null)
  const [pbr, setPBR] = useState<PBRConfig>({})
  const [bfdProfiles, setBfdProfiles] = useState<BFDProfile[]>([])

  const [vrfRows, setVrfRows] = useState<VRFRow[]>([])

  const [vrfContext, setVrfContext] = useState<string>('global')
  const [sectionAction, setSectionAction] = useState<SectionAction | null>(null)
  const [vrfRoutings, setVrfRoutings] = useState<Record<string, VRFRouting>>({})

  const { data: ifacesData } = useFetch<Record<string, unknown>>(
    () => api.apiConfigSectionGet({ section: 'interfaces' }) as Promise<Record<string, unknown>>
  )
  const ifaceNames = Object.keys(ifacesData ?? {})

  const vrfNames = vrfRows.map((r) => r.name).filter(Boolean)

  useEffect(() => {
    if (data && !initialized) {
      setStaticRows((data.static ?? []).map((r) => ({ ...r, id: newId() })))
      setBGPEnabled(!!data.bgp)
      setBGP(data.bgp ? { ...defaultBGP(), ...(data.bgp as BGPConfig) } : defaultBGP())
      setOSPFEnabled(!!data.ospf)
      setOSPF(data.ospf ? { ...defaultOSPF(), ...data.ospf } : defaultOSPF())
      setOSPF6Enabled(!!data.ospf6)
      setOSPF6(data.ospf6 ? { ...defaultOSPF6(), ...data.ospf6 } : defaultOSPF6())
      setRadvd((data.radvd as RADVDConfig) ?? null)
      setVrfRoutings((data.vrfs as Record<string, VRFRouting>) ?? {})
      setPBR(data.pbr ?? {})
      setBfdProfiles(data.bfd?.profiles ?? [])
      setInitialized(true)
      setRefreshKey((k) => k + 1)
    }
  }, [data, initialized])

  useEffect(() => {
    if (vrfsData && !vrfsInitialized) {
      setVrfRows(
        Object.entries(vrfsData).map(([name, cfg]) => ({ _id: newId(), name, table: cfg.table }))
      )
      setVrfsInitialized(true)
    }
  }, [vrfsData, vrfsInitialized])

  const getVRFBGPEnabled = (): boolean => {
    if (vrfContext === 'global') return bgpEnabled
    return !!vrfRoutings[vrfContext]?.bgp
  }
  const setVRFBGPEnabled = (v: boolean) => {
    if (vrfContext === 'global') { setBGPEnabled(v); return }
    setVrfRoutings((prev) => {
      const current = prev[vrfContext] ?? {}
      if (v) {
        return { ...prev, [vrfContext]: { ...current, bgp: current.bgp ?? defaultBGP() } }
      } else {
        const { bgp: _bgp, ...rest } = current
        return { ...prev, [vrfContext]: rest }
      }
    })
  }
  const getVRFBGP = (): BGPConfig => {
    if (vrfContext === 'global') return bgp
    return { ...defaultBGP(), ...vrfRoutings[vrfContext]?.bgp }
  }
  const setVRFBGP = (v: BGPConfig) => {
    if (vrfContext === 'global') { setBGP(v); return }
    setVrfRoutings((prev) => ({
      ...prev,
      [vrfContext]: { ...(prev[vrfContext] ?? {}), bgp: v },
    }))
  }

  const getVRFOSPFEnabled = (): boolean => {
    if (vrfContext === 'global') return ospfEnabled
    return !!vrfRoutings[vrfContext]?.ospf
  }
  const setVRFOSPFEnabled = (v: boolean) => {
    if (vrfContext === 'global') { setOSPFEnabled(v); return }
    setVrfRoutings((prev) => {
      const current = prev[vrfContext] ?? {}
      if (v) {
        return { ...prev, [vrfContext]: { ...current, ospf: current.ospf ?? defaultOSPF() } }
      } else {
        const { ospf: _ospf, ...rest } = current
        return { ...prev, [vrfContext]: rest }
      }
    })
  }
  const getVRFOSPF = (): OSPFConfig => {
    if (vrfContext === 'global') return ospf
    return { ...defaultOSPF(), ...vrfRoutings[vrfContext]?.ospf }
  }
  const setVRFOSPF = (v: OSPFConfig) => {
    if (vrfContext === 'global') { setOSPF(v); return }
    setVrfRoutings((prev) => ({
      ...prev,
      [vrfContext]: { ...(prev[vrfContext] ?? {}), ospf: v },
    }))
  }

  const getVRFOSPF6Enabled = (): boolean => {
    if (vrfContext === 'global') return ospf6Enabled
    return !!vrfRoutings[vrfContext]?.ospf6
  }
  const setVRFOSPF6Enabled = (v: boolean) => {
    if (vrfContext === 'global') { setOSPF6Enabled(v); return }
    setVrfRoutings((prev) => {
      const current = prev[vrfContext] ?? {}
      if (v) {
        return { ...prev, [vrfContext]: { ...current, ospf6: current.ospf6 ?? defaultOSPF6() } }
      } else {
        const { ospf6: _ospf6, ...rest } = current
        return { ...prev, [vrfContext]: rest }
      }
    })
  }
  const getVRFOSPF6 = (): OSPF6Config => {
    if (vrfContext === 'global') return ospf6
    return { ...defaultOSPF6(), ...vrfRoutings[vrfContext]?.ospf6 }
  }
  const setVRFOSPF6 = (v: OSPF6Config) => {
    if (vrfContext === 'global') { setOSPF6(v); return }
    setVrfRoutings((prev) => ({
      ...prev,
      [vrfContext]: { ...(prev[vrfContext] ?? {}), ospf6: v },
    }))
  }

  const getVRFStaticRows = (): RouteRow[] => {
    if (vrfContext === 'global') return staticRows
    return (vrfRoutings[vrfContext]?.static ?? []).map((r, i) => ({ ...r, id: i }))
  }
  const setVRFStaticRows: React.Dispatch<React.SetStateAction<RouteRow[]>> = (action) => {
    if (vrfContext === 'global') {
      setStaticRows(action)
      return
    }
    setVrfRoutings((prev) => {
      const current = prev[vrfContext] ?? {}
      const prevRows = (current.static ?? []).map((r, i) => ({ ...r, id: i }))
      const next = typeof action === 'function' ? action(prevRows) : action
      return {
        ...prev,
        [vrfContext]: {
          ...current,
          static: next.map(({ id: _id, ...rest }) => rest),
        },
      }
    })
  }

  const buildPayload = (): RoutingConfig => {
    const payload: RoutingConfig = {
      static: staticRows.map(({ id: _id, ...rest }) => rest),
    }
    if (bgpEnabled) payload.bgp = bgp
    if (ospfEnabled) payload.ospf = ospf
    if (ospf6Enabled) payload.ospf6 = ospf6
    if (radvd) payload.radvd = radvd
    if (data?.anycast) payload.anycast = data.anycast
    if (
      Object.keys(pbr.nexthop_groups ?? {}).length > 0 ||
      Object.keys(pbr.maps ?? {}).length > 0 ||
      Object.keys(pbr.policies ?? {}).length > 0
    ) payload.pbr = pbr
    if (bfdProfiles.length > 0) payload.bfd = { profiles: bfdProfiles }
    const declared = new Set(vrfRows.map((r) => r.name).filter(Boolean))
    const vrfs: Record<string, VRFRouting> = {}
    for (const [name, vr] of Object.entries(vrfRoutings)) {
      if (!declared.has(name)) continue
      if (vr.bgp || vr.ospf || vr.ospf6 || (vr.static && vr.static.length > 0)) {
        vrfs[name] = vr
      }
    }
    if (Object.keys(vrfs).length > 0) payload.vrfs = vrfs
    return payload
  }

  const handleSave = async () => {
    const vrfsPayload: Record<string, VrfsPayloadShape> = {}
    for (const { name, table } of vrfRows) {
      if (name) vrfsPayload[name] = { table }
    }
    const routingPayload = buildPayload()

    const put = (section: 'vrfs' | 'routing') =>
      api.apiConfigSectionPut({ section, body: section === 'vrfs' ? vrfsPayload : routingPayload })

    const putBoth = async (first: 'vrfs' | 'routing') => {
      await put(first)
      await put(first === 'vrfs' ? 'routing' : 'vrfs')
    }

    setSaving(true)
    try {
      try {
        await putBoth('vrfs')
      } catch {
        await putBoth('routing')
      }

      reset()
    } catch (err: unknown) {
      toast.error((err as Error).message || 'Failed to save')
    } finally {
      setSaving(false)
    }
  }

  if (isLoading) {
    return (
      <Spinner />
    )
  }

  const bgpSection = BGP_SECTIONS[activeTab]
  const ospfSection = OSPF_SECTIONS[activeTab]
  const ospf6Section = OSPF6_SECTIONS[activeTab]
  const pbrSection = PBR_SECTIONS[activeTab]
  const showVrfContext = vrfNames.length > 0 && (activeTab === 'static' || !!bgpSection || !!ospfSection || !!ospf6Section)
  const badges: Partial<Record<Tab, number>> = {
    'static': staticRows.length,
    'bgp-neighbors': bgp.neighbors.length,
    'bgp-prefix-lists': Object.keys(bgp.prefix_lists ?? {}).length,
    'bgp-route-maps': Object.keys(bgp.route_maps ?? {}).length,
    'ospf-areas': getVRFOSPF().areas?.length,
    'ospf-interfaces': Object.keys(getVRFOSPF().interfaces ?? {}).length,
    'ospf6-areas': getVRFOSPF6().areas?.length,
    'ospf6-interfaces': Object.keys(getVRFOSPF6().interfaces ?? {}).length,
    'vrfs': vrfRows.length,
  }
  const sections = TABS.map((tab) => ({ ...tab, badge: badges[tab.key] || undefined }))

  return (
    <div className="space-y-6">
      <PageHeader
        title="Routing"
        action={sectionAction && (sectionAction.items ? (
          <MenuButton label={sectionAction.label} sections={[sectionMenu(sectionAction)]} align="end" className="h-[var(--control-height)] px-2.5">
            <Plus className="h-4 w-4" aria-hidden="true" />{sectionAction.label}
          </MenuButton>
        ) : (
          <Button variant="suggested" onClick={sectionAction.onClick}>
            <Plus className="h-4 w-4" aria-hidden="true" />{sectionAction.label}
          </Button>
        ))}
        compactAction={sectionAction && (sectionAction.items ? (
          <MenuButton label={sectionAction.label} sections={[sectionMenu(sectionAction)]} align="end" className="h-[var(--control-height)] w-[var(--control-height)]">
            <Plus className="h-6 w-6 text-primary" aria-hidden="true" />
          </MenuButton>
        ) : (
          <Button variant="ghost" size="icon" aria-label={sectionAction.label} title={sectionAction.label} onClick={sectionAction.onClick}>
            <Plus className="h-6 w-6 text-primary" aria-hidden="true" />
          </Button>
        ))}
      />
      {activeTab === 'nat'
        ? natState && <DraftControls isDirty={natState.isDirty} saving={natState.saving} onClick={natState.save} onCancel={natState.cancel} />
        : <DraftControls isDirty={isDirty} saving={saving} onClick={handleSave} />}

      <SectionNav items={sections} active={activeTab} onChange={setActiveTab} initiallyEntered={deepLinked}>
        {showVrfContext && (
          <PreferencesGroup className="mb-6 max-w-3xl">
            <ChoiceRow
              title="VRF"
              value={vrfContext}
              choices={[{ value: 'global', label: 'global' }, ...vrfNames.map((name) => ({ value: name, label: name }))]}
              onChange={setVrfContext}
            />
          </PreferencesGroup>
        )}

        <SectionActionContext.Provider value={setSectionAction}>
          <div key={refreshKey} className="max-w-3xl">
            {activeTab === 'static' && (
              <StaticRoutesTab
                rows={vrfContext === 'global' ? staticRows : getVRFStaticRows()}
                setRows={setVRFStaticRows}
                onDirty={markDirty}
              />
            )}
            {bgpSection && (
              <BGPTab
                key={vrfContext}
                section={bgpSection}
                bgp={getVRFBGP()}
                setBGP={setVRFBGP}
                enabled={getVRFBGPEnabled()}
                setEnabled={setVRFBGPEnabled}
                vrfNames={vrfNames}
                bfdProfileNames={bfdProfiles.map((p) => p.name).filter(Boolean)}
                prefixLists={bgp.prefix_lists ?? {}}
                setPrefixLists={(prefix_lists) => { setBGP({ ...bgp, prefix_lists }); markDirty() }}
                routeMaps={bgp.route_maps ?? {}}
                setRouteMaps={(route_maps) => { setBGP({ ...bgp, route_maps }); markDirty() }}
                sharedPrefixLists={bgp.shared_prefix_lists ?? []}
                setSharedPrefixLists={(shared_prefix_lists) => { setBGP({ ...bgp, shared_prefix_lists }); markDirty() }}
                sharedRouteMaps={bgp.shared_route_maps ?? []}
                setSharedRouteMaps={(shared_route_maps) => { setBGP({ ...bgp, shared_route_maps }); markDirty() }}
                onDirty={markDirty}
              />
            )}
            {activeTab === 'bfd' && (
              <BFDTab profiles={bfdProfiles} setProfiles={setBfdProfiles} onDirty={markDirty} />
            )}
            {ospfSection && (
              <OSPFTab
                key={vrfContext}
                section={ospfSection}
                ospf={getVRFOSPF()}
                setOSPF={setVRFOSPF}
                enabled={getVRFOSPFEnabled()}
                setEnabled={setVRFOSPFEnabled}
                onDirty={markDirty}
                ifaceNames={ifaceNames}
              />
            )}
            {ospf6Section && (
              <OSPF6Tab
                key={vrfContext}
                section={ospf6Section}
                ospf6={getVRFOSPF6()}
                setOSPF6={setVRFOSPF6}
                enabled={getVRFOSPF6Enabled()}
                setEnabled={setVRFOSPF6Enabled}
                onDirty={markDirty}
                ifaceNames={ifaceNames}
              />
            )}
            {activeTab === 'radvd' && (
              <RadvdTab radvd={radvd} onChange={setRadvd} onDirty={markDirty} ifaceNames={ifaceNames} />
            )}
            {activeTab === 'vrfs' && (
              <VRFsTab rows={vrfRows} setRows={setVrfRows} onDirty={markDirty} />
            )}
            {pbrSection && (
              <PBRTab section={pbrSection} pbr={pbr} setPBR={setPBR} vrfNames={vrfNames} onDirty={markDirty} />
            )}
            {activeTab === 'nat' && <NatPanel onStateChange={setNatState} />}
          </div>
        </SectionActionContext.Provider>
      </SectionNav>
    </div>
  )
}
