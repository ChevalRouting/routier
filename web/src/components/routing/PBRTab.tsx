import { plural } from '@/lib/utils'
import { EntityRow } from '@/components/ui/EntityRow'
import { VarPickerInput } from '@/components/VarPickerInput'
import { Badge, Button, EmptyState, Input, Sheet, PreferencesGroup, EntryRow, ComboRow, Row, TableGroup } from 'cheval-ui'
import { ArrowRightLeft, Network, Plus, Waypoints } from 'lucide-react'
import { useEffect, useState } from 'react'
import { PBRMapEntryCard } from '@/components/routing/PBRTabParts/PBRMapEntryCard'
import { RowMenu } from '@/components/routing/RowMenu'
import { useSectionAction } from './sectionAction'
import { newId } from './shared'
import { PBRConfig, PBRMapEntry, PBRNexthop, PBRNexthopGroup, PBRSubTab } from './types'

type NexthopsShape = { _id: number }

type EntriesShape = { _id: number }

type PbrToRowsShape = {
  groups: PBRNexthopGroupRow[]
  maps: PBRMapRow[]
  policies: PBRPolicyRow[]
}

type PBRTabShape = {
  section: PBRSubTab
  pbr: PBRConfig
  setPBR: (p: PBRConfig) => void
  vrfNames: string[]
  onDirty: () => void
}

type EShape = { _id: number }


export interface PBRNexthopGroupRow { _id: number; name: string; nexthops: (PBRNexthop & NexthopsShape)[] }
export interface PBRMapRow { _id: number; name: string; entries: (PBRMapEntry & EntriesShape)[] }
export interface PBRPolicyRow { _id: number; iface: string; map: string }

export function pbrToRows(pbr: PBRConfig): PbrToRowsShape {
  let id = 0
  const groups: PBRNexthopGroupRow[] = Object.entries(pbr.nexthop_groups ?? {}).map(([name, g]) => ({
    _id: ++id,
    name,
    nexthops: g.nexthops.map((nh) => ({ ...nh, _id: ++id })),
  }))
  const maps: PBRMapRow[] = Object.entries(pbr.maps ?? {}).map(([name, entries]) => ({
    _id: ++id,
    name,
    entries: entries.map((e) => ({ ...e, _id: ++id })),
  }))
  const policies: PBRPolicyRow[] = Object.entries(pbr.policies ?? {}).map(([iface, map]) => ({
    _id: ++id,
    iface,
    map,
  }))
  return { groups, maps, policies }
}

export function rowsToPBR(
  groups: PBRNexthopGroupRow[],
  maps: PBRMapRow[],
  policies: PBRPolicyRow[],
): PBRConfig {
  const nexthop_groups: Record<string, PBRNexthopGroup> = {}
  for (const g of groups) {
    if (!g.name) continue
    nexthop_groups[g.name] = {
      nexthops: g.nexthops.map(({ _id: _i, ...nh }) => nh).filter((nh) => nh.address || nh.dev),
    }
  }
  const mapsOut: Record<string, PBRMapEntry[]> = {}
  for (const m of maps) {
    if (!m.name) continue
    mapsOut[m.name] = m.entries
      .filter((e) => e.seq > 0)
      .map(({ _id: _i, ...e }) => e)
  }
  const policiesOut: Record<string, string> = {}
  for (const p of policies) {
    if (p.iface && p.map) policiesOut[p.iface] = p.map
  }
  return { nexthop_groups, maps: mapsOut, policies: policiesOut }
}

export function PBRTab({
  section: subTab, pbr, setPBR, vrfNames, onDirty,
}: PBRTabShape) {
  const [groups, setGroups] = useState<PBRNexthopGroupRow[]>([])
  const [maps, setMaps] = useState<PBRMapRow[]>([])
  const [policies, setPolicies] = useState<PBRPolicyRow[]>([])
  const [inited, setInited] = useState(false)
  const [openGroupId, setOpenGroupId] = useState<number | null>(null)
  const [openMapId, setOpenMapId] = useState<number | null>(null)
  const [pendingGroupNew, setPendingGroupNew] = useState(false)
  const [pendingMapNew, setPendingMapNew] = useState(false)

  useEffect(() => {
    if (!inited) {
      const r = pbrToRows(pbr)
      setGroups(r.groups)
      setMaps(r.maps)
      setPolicies(r.policies)
      setInited(true)
    }
  }, [pbr, inited])

  const sync = (g: PBRNexthopGroupRow[], m: PBRMapRow[], p: PBRPolicyRow[]) => {
    setPBR(rowsToPBR(g, m, p))
    onDirty()
  }

  const setGroupsAndSync = (next: PBRNexthopGroupRow[]) => { setGroups(next); sync(next, maps, policies) }
  const setMapsAndSync = (next: PBRMapRow[]) => { setMaps(next); sync(groups, next, policies) }
  const setPoliciesAndSync = (next: PBRPolicyRow[]) => { setPolicies(next); sync(groups, maps, next) }

  const handleAddGroup = () => {
    const g: PBRNexthopGroupRow = { _id: newId(), name: '', nexthops: [] }
    const next = [...groups, g]
    setGroups(next)
    setOpenGroupId(g._id)
    setPendingGroupNew(true)
  }
  const handleCloseGroupSheet = () => {
    if (pendingGroupNew && openGroupId !== null) {
      const g = groups.find((x) => x._id === openGroupId)
      if (!g?.name?.trim()) {
        setGroupsAndSync(groups.filter((x) => x._id !== openGroupId))
      } else {
        sync(groups, maps, policies)
      }
    }
    setOpenGroupId(null)
    setPendingGroupNew(false)
  }
  const handleCancelNewGroup = () => {
    setGroups(groups.filter((x) => x._id !== openGroupId))
    setOpenGroupId(null)
    setPendingGroupNew(false)
  }
  const handleCommitNewGroup = () => {
    sync(groups, maps, policies)
    setOpenGroupId(null)
    setPendingGroupNew(false)
  }
  const updateGroup = (id: number, patch: Partial<PBRNexthopGroupRow>) => {
    const next = groups.map((g) => g._id === id ? { ...g, ...patch } : g)
    setGroups(next)
    if (!pendingGroupNew) sync(next, maps, policies)
  }
  const removeGroup = (id: number) => {
    setGroupsAndSync(groups.filter((g) => g._id !== id))
    if (openGroupId === id) { setOpenGroupId(null); setPendingGroupNew(false) }
  }
  const addNexthop = (gid: number) => {
    const next = groups.map((g) =>
      g._id === gid ? { ...g, nexthops: [...g.nexthops, { _id: newId(), address: '', dev: '', nexthop_vrf: '' }] } : g
    )
    setGroups(next)
    if (!pendingGroupNew) sync(next, maps, policies)
  }
  const removeNexthop = (gid: number, nhId: number) => {
    const next = groups.map((g) =>
      g._id === gid ? { ...g, nexthops: g.nexthops.filter((nh) => nh._id !== nhId) } : g
    )
    setGroups(next)
    if (!pendingGroupNew) sync(next, maps, policies)
  }
  const updateNexthop = (gid: number, nhId: number, patch: Partial<PBRNexthop>) => {
    const next = groups.map((g) =>
      g._id === gid ? { ...g, nexthops: g.nexthops.map((nh) => nh._id === nhId ? { ...nh, ...patch } : nh) } : g
    )
    setGroups(next)
    if (!pendingGroupNew) sync(next, maps, policies)
  }

  const handleAddMap = () => {
    const m: PBRMapRow = { _id: newId(), name: '', entries: [] }
    const next = [...maps, m]
    setMaps(next)
    setOpenMapId(m._id)
    setPendingMapNew(true)
  }
  const handleCloseMapSheet = () => {
    if (pendingMapNew && openMapId !== null) {
      const m = maps.find((x) => x._id === openMapId)
      if (!m?.name?.trim()) {
        setMapsAndSync(maps.filter((x) => x._id !== openMapId))
      } else {
        sync(groups, maps, policies)
      }
    }
    setOpenMapId(null)
    setPendingMapNew(false)
  }
  const handleCancelNewMap = () => {
    setMaps(maps.filter((x) => x._id !== openMapId))
    setOpenMapId(null)
    setPendingMapNew(false)
  }
  const handleCommitNewMap = () => {
    sync(groups, maps, policies)
    setOpenMapId(null)
    setPendingMapNew(false)
  }
  const updateMap = (id: number, patch: Partial<PBRMapRow>) => {
    const next = maps.map((m) => m._id === id ? { ...m, ...patch } : m)
    setMaps(next)
    if (!pendingMapNew) sync(groups, next, policies)
  }
  const removeMap = (id: number) => {
    setMapsAndSync(maps.filter((m) => m._id !== id))
    if (openMapId === id) { setOpenMapId(null); setPendingMapNew(false) }
  }
  const addEntry = (mid: number) => {
    const seq = Math.max(0, ...(maps.find((m) => m._id === mid)?.entries.map((x) => x.seq) ?? [])) + 10
    const e: PBRMapEntry & EShape = { _id: newId(), seq, match_src: '', match_dst: '', set_nexthop_group: '', set_nexthop: '', set_vrf: '' }
    const next = maps.map((m) => m._id === mid ? { ...m, entries: [...m.entries, e] } : m)
    setMaps(next)
    if (!pendingMapNew) sync(groups, next, policies)
  }
  const removeEntry = (mid: number, eid: number) => {
    const next = maps.map((m) => m._id === mid ? { ...m, entries: m.entries.filter((e) => e._id !== eid) } : m)
    setMapsAndSync(next)
  }
  const updateEntry = (mid: number, eid: number, patch: Partial<PBRMapEntry>) => {
    const next = maps.map((m) =>
      m._id === mid ? { ...m, entries: m.entries.map((e) => e._id === eid ? { ...e, ...patch } : e) } : m
    )
    setMaps(next)
    if (!pendingMapNew) sync(groups, next, policies)
  }

  const [openPolicyId, setOpenPolicyId] = useState<number | null>(null)
  const addPolicy = () => {
    const p: PBRPolicyRow = { _id: newId(), iface: '', map: '' }
    setPoliciesAndSync([...policies, p])
    setOpenPolicyId(p._id)
  }
  const removePolicy = (id: number) => setPoliciesAndSync(policies.filter((p) => p._id !== id))
  const updatePolicy = (id: number, patch: Partial<PBRPolicyRow>) =>
    setPoliciesAndSync(policies.map((p) => p._id === id ? { ...p, ...patch } : p))

  const groupNames = groups.map((g) => g.name).filter(Boolean)
  const openGroup = openGroupId !== null ? groups.find((g) => g._id === openGroupId) ?? null : null
  const openMap = openMapId !== null ? maps.find((m) => m._id === openMapId) ?? null : null
  const openPolicy = openPolicyId !== null ? policies.find((p) => p._id === openPolicyId) ?? null : null
  const sectionAction = { 'nexthop-groups': { label: 'Add Group…', run: handleAddGroup }, 'maps': { label: 'Add Map…', run: handleAddMap }, 'policies': { label: 'Add Policy…', run: addPolicy } }[subTab]

  useSectionAction(sectionAction.label, sectionAction.run)

  return (
    <div className="space-y-5">
      {subTab === 'nexthop-groups' && (
        <div className="space-y-4">
          {groups.length === 0 ? (
            <EmptyState
              icon={<Network />}
              title="No Nexthop Groups"
              action={<Button variant="suggested" onClick={handleAddGroup}><Plus className="h-4 w-4" aria-hidden="true" />Add Group…</Button>}
            />
          ) : (
            <PreferencesGroup title="Nexthop Groups">
              {groups.map((g) => (
                <EntityRow key={g._id} title={g.name} onOpen={() => setOpenGroupId(g._id)} onRemove={() => removeGroup(g._id)} removeLabel="Remove Group">
                  <Badge variant="outline">{plural(g.nexthops.length, 'nexthop')}</Badge>
                  {g.nexthops.slice(0, 3).map((nh) => (
                    <Badge key={nh._id} variant="outline" className="font-mono">{nh.address || nh.dev || nh.nexthop_vrf || '-'}</Badge>
                  ))}
                </EntityRow>
              ))}
            </PreferencesGroup>
          )}

          <Sheet
            open={openGroupId !== null}
            onClose={pendingGroupNew ? handleCancelNewGroup : handleCloseGroupSheet}
            title={openGroup?.name || 'New Nexthop Group'}
            dirty={pendingGroupNew ? undefined : false}
            footer={pendingGroupNew && (
              <>
                <Button variant="outline" onClick={handleCancelNewGroup}>Cancel</Button>
                <Button variant="suggested" onClick={handleCommitNewGroup} disabled={!openGroup?.name.trim()}>Add Group</Button>
              </>
            )}
          >
            {openGroup && (
              <div className="space-y-6">
                <PreferencesGroup>
                  <EntryRow title="Name" autoFocus={pendingGroupNew} value={openGroup.name} onChange={(e) => updateGroup(openGroup._id, { name: e.target.value })} placeholder="group-name" className="font-mono" />
                </PreferencesGroup>
                <PreferencesGroup
                  title="Nexthops"
                  header={<Button variant="ghost" size="sm" onClick={() => addNexthop(openGroup._id)}><Plus className="h-4 w-4" aria-hidden="true" />Add Nexthop</Button>}
                >
                  {openGroup.nexthops.length === 0 && <Row title={<span className="text-muted-foreground">No Nexthops</span>} />}
                  {openGroup.nexthops.map((nh) => (
                    <div key={nh._id} className="flex flex-wrap items-center gap-2 px-4 py-2 sm:flex-nowrap">
                      <Input value={nh.address ?? ''} onChange={(e) => updateNexthop(openGroup._id, nh._id, { address: e.target.value })} placeholder="address" aria-label="Address" className="min-w-0 flex-1 basis-64 font-mono" />
                      <Input value={nh.dev ?? ''} onChange={(e) => updateNexthop(openGroup._id, nh._id, { dev: e.target.value })} placeholder="interface" aria-label="Interface" className="w-32 font-mono" />
                      <VarPickerInput value={nh.nexthop_vrf ?? ''} onChange={(v) => updateNexthop(openGroup._id, nh._id, { nexthop_vrf: v })} vars={vrfNames} placeholder="nexthop-vrf" prefix="" label="VRFs" mono wrapperClassName="w-44" />
                      <RowMenu label="Nexthop Actions" removeLabel="Remove Nexthop" onRemove={() => removeNexthop(openGroup._id, nh._id)} />
                    </div>
                  ))}
                </PreferencesGroup>
              </div>
            )}
          </Sheet>
        </div>
      )}

      {subTab === 'maps' && (
        <div className="space-y-4">
          {maps.length === 0 ? (
            <EmptyState
              icon={<Waypoints />}
              title="No Maps"
              action={<Button variant="suggested" onClick={handleAddMap}><Plus className="h-4 w-4" aria-hidden="true" />Add Map…</Button>}
            />
          ) : (
            <PreferencesGroup title="Maps">
              {maps.map((m) => (
                <EntityRow key={m._id} title={m.name} onOpen={() => setOpenMapId(m._id)} onRemove={() => removeMap(m._id)} removeLabel="Remove Map">
                  <Badge variant="outline">{plural(m.entries.length, 'entry', 'entries')}</Badge>
                </EntityRow>
              ))}
            </PreferencesGroup>
          )}

          <Sheet
            open={openMapId !== null}
            onClose={pendingMapNew ? handleCancelNewMap : handleCloseMapSheet}
            title={openMap?.name || 'New Map'}
            dirty={pendingMapNew ? undefined : false}
            footer={pendingMapNew && (
              <>
                <Button variant="outline" onClick={handleCancelNewMap}>Cancel</Button>
                <Button variant="suggested" onClick={handleCommitNewMap} disabled={!openMap?.name.trim()}>Add Map</Button>
              </>
            )}
          >
            {openMap && (
              <div className="space-y-6">
                <PreferencesGroup>
                  <EntryRow title="Name" autoFocus={pendingMapNew} value={openMap.name} onChange={(e) => updateMap(openMap._id, { name: e.target.value })} placeholder="map-name" className="font-mono" />
                </PreferencesGroup>
                <TableGroup
                  title="Entries"
                  className="space-y-4"
                  header={<Button variant="ghost" size="sm" onClick={() => addEntry(openMap._id)}><Plus className="h-4 w-4" aria-hidden="true" />Add Entry</Button>}
                >
                  {openMap.entries.map((e) => (
                    <PBRMapEntryCard
                      key={e._id}
                      entry={e}
                      groupNames={groupNames}
                      vrfNames={vrfNames}
                      onChange={(patch) => updateEntry(openMap._id, e._id, patch)}
                      onRemove={() => removeEntry(openMap._id, e._id)}
                    />
                  ))}
                </TableGroup>
              </div>
            )}
          </Sheet>
        </div>
      )}

      {subTab === 'policies' && (
        <div className="space-y-4">
          {policies.length === 0 ? (
            <EmptyState
              icon={<ArrowRightLeft />}
              title="No Policies"
              action={<Button variant="suggested" onClick={addPolicy}><Plus className="h-4 w-4" aria-hidden="true" />Add Policy…</Button>}
            />
          ) : (
            <PreferencesGroup title="Policies">
              {policies.map((p) => (
                <EntityRow key={p._id} title={p.iface} placeholder="New Policy" onOpen={() => setOpenPolicyId(p._id)} onRemove={() => removePolicy(p._id)} removeLabel="Remove Policy">
                  {p.map && <span className="font-mono text-muted-foreground">{p.map}</span>}
                </EntityRow>
              ))}
            </PreferencesGroup>
          )}

          <Sheet open={openPolicy !== null} onClose={() => setOpenPolicyId(null)} title={openPolicy?.iface || 'New Policy'} dirty={false}>
            {openPolicy && (
              <PreferencesGroup>
                <EntryRow title="Interface" autoFocus={!openPolicy.iface} value={openPolicy.iface} onChange={(e) => updatePolicy(openPolicy._id, { iface: e.target.value })} placeholder="eth0" className="font-mono" />
                <ComboRow title="Map">
                  <VarPickerInput value={openPolicy.map} onChange={(v) => updatePolicy(openPolicy._id, { map: v })} vars={maps.map((m) => m.name)} placeholder="map-name" prefix="" label="Route Maps" mono />
                </ComboRow>
              </PreferencesGroup>
            )}
          </Sheet>
        </div>
      )}
    </div>
  )
}
