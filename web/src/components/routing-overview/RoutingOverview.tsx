import { NodePositions } from '@/components/routing-overview/shared'
import { BGPPeerSessions } from '@/components/routing/overview/BGPPeerSessions'
import { groupBGPPeers } from '@/components/routing/overview/bgpPeers'
import { buildGraph, protoForNode } from '@/components/routing/overview/graph'
import { layoutTopology } from '@/components/routing/overview/layout'
import { KernelRouteTable } from '@/components/routing/overview/KernelRouteTable'
import { LearnedRouteTable } from '@/components/routing/overview/LearnedRouteTable'
import {
  edgeTypes,
  FitViewOnChange,
  nodeTypes,
} from '@/components/routing/overview/nodes'
import {
  RoutingConfig,
  Tunnel,
  WgIface,
} from '@/components/routing/overview/types'
import { api } from '@/lib/client'
import { BORDER, PRIMARY, topoNodeColor } from '@/lib/palette'
import { useFetch } from '@/lib/useFetch'
import { plural } from '@/lib/utils'
import {
  Background,
  Controls,
  MiniMap,
  Panel,
  type Node,
  type OnNodeDrag,
  type OnNodesChange,
  ReactFlow,
  applyNodeChanges,
} from '@xyflow/react'
import '@xyflow/react/dist/style.css'
import { Button, EmptyState, Spinner, StatStrip, type StatItem, TableGroup, useTheme } from 'cheval-ui'
import { ChevronDown, ChevronRight, Waypoints } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'

interface TunnelInterface extends Tunnel { type?: string }

type RoutingOverviewShape4 = { hostname?: string }

type RoutingOverviewShape3 = { hostname?: string }

type RoutingOverviewShape2 = { table: number }

type RoutingOverviewShape = { table: number }

export default function RoutingOverview() {
  const navigate = useNavigate()
  const { theme } = useTheme()
  const { data: routing, isLoading } = useFetch<RoutingConfig>(
    () =>
      api.apiConfigSectionGet({ section: 'routing' }) as Promise<RoutingConfig>,
  )
  const { data: fullConfig } = useFetch<RoutingOverviewShape4>(
    () => api.apiConfigGet() as unknown as Promise<RoutingOverviewShape3>,
  )
  const { data: interfacesData } = useFetch<Record<string, TunnelInterface>>(
    () =>
      api.apiConfigSectionGet({ section: 'interfaces' }) as Promise<
        Record<string, TunnelInterface>
      >,
  )
  const { data: wireguardData } = useFetch<Record<string, WgIface>>(
    () =>
      api.apiConfigSectionGet({ section: 'vpn.wireguard' }) as Promise<
        Record<string, WgIface>
      >,
  )
  const { data: savedLayout, reload: reloadLayout } = useFetch<NodePositions>(
    () => api.apiUiLayoutGet() as Promise<NodePositions>,
  )
  const { data: statsData } = useFetch(() => api.apiStatsGet())
  const { data: learnedRoutes } = useFetch(() => api.apiRoutingLearnedGet())
  const { data: kernelRoutesData } = useFetch(() =>
    api.apiRoutingRoutesGet({ default_only: true }),
  )
  const { data: haStatus } = useFetch(() => api.apiHaStatusGet())
  const { data: vrfDeclarationsData } = useFetch<
    Record<string, RoutingOverviewShape2>
  >(
    () =>
      api.apiConfigSectionGet({ section: 'vrfs' }) as Promise<
        Record<string, RoutingOverviewShape>
      >,
  )

  const [selectedProto, setSelectedProto] = useState<string | null>('all')
  const [selectedNodeId, setSelectedNodeId] = useState<string | null>(null)
  const [learnedOpen, setLearnedOpen] = useState<Record<string, boolean>>({
    ospf: true,
    bgp: true,
  })
  const saveTimer = useRef<ReturnType<typeof setTimeout>>()
  const flowNodesRef = useRef<Node[]>([])
  const prevNodeIdsRef = useRef<string>('')

  const kernelRoutes = useMemo(() => kernelRoutesData?.routes ?? [], [kernelRoutesData])

  const bgpPeers = useMemo(
    () => groupBGPPeers(routing?.bgp?.neighbors ?? [], wireguardData ?? {}, statsData?.bgp?.peers ?? []),
    [routing, wireguardData, statsData],
  )

  const graph = useMemo(
    () =>
      buildGraph({
        routing: routing ?? {},
        tunnels: Object.fromEntries(Object.entries(interfacesData ?? {}).filter(([, iface]) => iface.type === 'tunnel')),
        wireguard: wireguardData ?? {},
        hostname: fullConfig?.hostname ?? 'router',
        bgpPeers,
        ospfNeighbors: statsData?.ospf?.neighbors ?? [],
        vrrpInstances: haStatus?.vrrp ?? [],
        kernelRoutes,
        vrfDeclarations: vrfDeclarationsData ?? {},
        selectedNodeId,
      }),
    [
      routing,
      interfacesData,
      wireguardData,
      fullConfig,
      bgpPeers,
      statsData,
      haStatus,
      kernelRoutes,
      vrfDeclarationsData,
      selectedNodeId,
    ],
  )
  const { nodes: baseNodes, edges } = useMemo(() => layoutTopology(graph.nodes, graph.edges), [graph])
  const measuredLayoutRef = useRef('')
  const draggedRef = useRef<NodePositions>({})

  const [flowNodes, setFlowNodes] = useState<Node[]>([])
  const [fitVersion, setFitVersion] = useState(0)
  useEffect(() => {
    const newIds = baseNodes
      .map((n) => n.id)
      .sort()
      .join(',')
    const idsChanged = newIds !== prevNodeIdsRef.current
    prevNodeIdsRef.current = newIds

    const saved = savedLayout ?? {}
    const merged = { ...saved, ...draggedRef.current }

    const next =
      Object.keys(merged).length > 0
        ? baseNodes.map((n) =>
            merged[n.id] ? { ...n, position: merged[n.id] } : n,
          )
        : baseNodes
    setFlowNodes(next)
    flowNodesRef.current = next

    if (idsChanged && baseNodes.length > 0) setFitVersion((v) => v + 1)
  }, [baseNodes, savedLayout])

  useEffect(() => {
    const key = prevNodeIdsRef.current
    const saved = savedLayout ?? {}
    const ids = flowNodes.map((n) => n.id).sort().join(',')
    if (!key || ids !== key || measuredLayoutRef.current === key) return
    if (flowNodes.some((n) => !n.measured?.width) || flowNodes.some((n) => saved[n.id] || draggedRef.current[n.id])) return
    measuredLayoutRef.current = key
    const next = layoutTopology(flowNodes, edges).nodes
    flowNodesRef.current = next
    setFlowNodes(next)
    setFitVersion((v) => v + 1)
  }, [flowNodes, edges, savedLayout])

  const onNodesChange: OnNodesChange = useCallback(
    (changes) =>
      setFlowNodes((nds) => {
        const next = applyNodeChanges(changes, nds)
        flowNodesRef.current = next
        return next
      }),
    [],
  )

  const onNodeDragStop: OnNodeDrag = useCallback(() => {
    const positions: NodePositions = {}
    for (const n of flowNodesRef.current) positions[n.id] = n.position
    draggedRef.current = positions
    clearTimeout(saveTimer.current)
    saveTimer.current = setTimeout(
      () => api.apiUiLayoutPut({ body: positions }),
      600,
    )
  }, [])

  const showAll = () => {
    setSelectedProto('all')
    setSelectedNodeId(null)
  }

  const resetLayout = useCallback(() => {
    flowNodesRef.current = baseNodes
    measuredLayoutRef.current = ''
    draggedRef.current = {}
    setFlowNodes(baseNodes)
    api.apiUiLayoutPut({ body: {} }).then(() => reloadLayout(true)).catch(() => {})
    setFitVersion((v) => v + 1)
  }, [baseNodes, reloadLayout])

  const onNodeClick = useCallback((_: React.MouseEvent, node: Node) => {
    const proto = protoForNode(node.id)
    if (!proto) return
    setSelectedProto((prev) => {
      if (prev === proto) {
        setSelectedNodeId(null)
        return 'all'
      }
      setSelectedNodeId(node.id)
      return proto
    })
  }, [])

  const onNodeDoubleClick = useCallback(
    (_: React.MouseEvent, node: Node) => {
      const dest: Record<string, string> = {
        bgp: '/routing',
        ospf: '/routing',
        static: '/routing',
      }
      const proto = protoForNode(node.id)
      if (proto && dest[proto]) navigate(dest[proto])
    },
    [navigate],
  )

  const tunnelCount = Object.values(interfacesData ?? {}).filter((iface) => iface.type === 'tunnel').length
  const wgCount = Object.keys(wireguardData ?? {}).length

  const vrfCount = Object.keys(routing?.vrfs ?? {}).length

  const hasContent =
    (routing?.static?.length ?? 0) > 0 ||
    routing?.bgp != null ||
    routing?.ospf != null ||
    routing?.ospf6 != null ||
    tunnelCount > 0 ||
    wgCount > 0 ||
    vrfCount > 0 ||
    kernelRoutes.length > 0

  if (isLoading) return <Spinner />

  const selectedNodeTitle = selectedNodeId
    ? ((flowNodes.find((n) => n.id === selectedNodeId)?.data?.nodeTitle as
        | string
        | undefined) ??
      selectedProto ??
      '')
    : (selectedProto ?? '')

  const selectedPeer = bgpPeers.find((p) => p.id === selectedNodeId)

  const frrProtoKey =
    selectedProto === 'ospf' || selectedProto === 'bgp' ? selectedProto : null
  const frrSelectedRoutes = frrProtoKey
    ? (learnedRoutes?.[frrProtoKey] ?? [])
    : []

  const routeTableTitle =
    selectedProto === 'all'
      ? 'All Routes'
      : selectedProto
        ? `${selectedNodeTitle}, Routes`
        : ''

  const wgPeers = Object.values(wireguardData ?? {}).reduce((s, w) => s + (w.peers?.length ?? 0), 0)
  const ospfNeighbors = statsData?.ospf?.neighbors?.length ?? 0
  const stats: StatItem[] = [
    ...(routing?.bgp ? [{ key: 'bgp', label: 'BGP', value: `AS${routing.bgp.asn}`, caption: `${plural(routing.bgp.neighbors?.length ?? 0, 'neighbor')}${routing.bgp.router_id ? ` · ID ${routing.bgp.router_id}` : ''}` }] : []),
    ...(routing?.ospf ? [{ key: 'ospf', label: 'OSPF Areas', value: routing.ospf.areas?.length ?? 0, caption: `${plural(ospfNeighbors, 'live neighbor')}${routing.ospf.router_id ? ` · ID ${routing.ospf.router_id}` : ''}` }] : []),
    ...(routing?.ospf6 ? [{ key: 'ospf6', label: 'OSPFv3 Areas', value: routing.ospf6.areas?.length ?? 0, caption: routing.ospf6.router_id ? `ID ${routing.ospf6.router_id}` : undefined }] : []),
    ...((routing?.static?.length ?? 0) > 0 ? [{ key: 'static', label: 'Static Routes', value: routing!.static!.length, caption: 'Kernel-managed (proto routier)' }] : []),
    ...(kernelRoutes.length > 0 ? [{ key: 'default', label: 'Default Routes', value: kernelRoutes.length }] : []),
    ...(vrfCount > 0 ? [{ key: 'vrfs', label: 'VRFs', value: vrfCount, caption: `${Object.values(routing?.vrfs ?? {}).filter((v) => v.bgp || v.ospf || v.ospf6).length} with routing protocols` }] : []),
    ...(tunnelCount > 0 ? [{ key: 'tunnels', label: 'Tunnels', value: tunnelCount }] : []),
    ...(wgCount > 0 ? [{ key: 'wireguard', label: 'WireGuard Interfaces', value: wgCount, caption: plural(wgPeers, 'peer') }] : []),
  ]

  return (
    <div className="space-y-6">
      {stats.length > 0 && <StatStrip items={stats} />}

      <div className="h-[60dvh] min-h-80 overflow-hidden rounded-[var(--radius-card)] bg-card [box-shadow:var(--card-shadow)]">
        {hasContent ? (
          <ReactFlow
            nodes={flowNodes}
            edges={edges}
            nodeTypes={nodeTypes}
            edgeTypes={edgeTypes}
            onNodesChange={onNodesChange}
            onNodeDragStop={onNodeDragStop}
            onNodeClick={onNodeClick}
            onNodeDoubleClick={onNodeDoubleClick}
            fitView
            fitViewOptions={{ padding: 0.25 }}
            nodesDraggable
            nodesConnectable={false}
            colorMode={theme}
            proOptions={{ hideAttribution: true }}
          >
            <FitViewOnChange version={fitVersion} />
            <Background gap={16} color={BORDER} />
            <Controls showInteractive={false} />
            <MiniMap
              className="max-md:!hidden"
              nodeColor={(n) => n.id === 'router' ? PRIMARY : topoNodeColor(n.id)}
            />
            <Panel position="top-right" className="flex gap-2">
              {selectedProto && selectedProto !== 'all' && (
                <Button size="sm" onClick={showAll}>Show All</Button>
              )}
              <Button size="sm" onClick={resetLayout}>Reset Layout</Button>
            </Panel>
          </ReactFlow>
        ) : (
          <div className="flex h-full items-center justify-center">
            <EmptyState icon={<Waypoints />} title="No Routing Data" />
          </div>
        )}
      </div>

      {selectedProto && (
        <TableGroup title={routeTableTitle} className="space-y-4">
          {selectedPeer && <BGPPeerSessions peer={selectedPeer} />}
          <KernelRouteTable proto={selectedProto} />
          {frrSelectedRoutes.length > 0 && (
            <TableGroup title={`FRR RIB (${frrSelectedRoutes.length})`}>
              <LearnedRouteTable routes={frrSelectedRoutes} />
            </TableGroup>
          )}
        </TableGroup>
      )}

      {(['ospf', 'bgp'] as const).map((proto) => {
        const list = learnedRoutes?.[proto] ?? []
        if (list.length === 0 || frrProtoKey === proto) return null
        const open = learnedOpen[proto] ?? false
        const label = proto === 'ospf' ? 'OSPF' : 'BGP'
        return (
          <TableGroup
            key={proto}
            title={`${label} Learned Routes (${list.length})`}
            header={(
              <Button variant="ghost" size="sm" aria-expanded={open} onClick={() => setLearnedOpen((v) => ({ ...v, [proto]: !v[proto] }))}>
                {open ? <ChevronDown className="h-4 w-4" aria-hidden="true" /> : <ChevronRight className="h-4 w-4" aria-hidden="true" />}
                {open ? 'Hide' : 'Show'}
              </Button>
            )}
          >
            {open && <LearnedRouteTable routes={list} />}
          </TableGroup>
        )
      })}
    </div>
  )
}
