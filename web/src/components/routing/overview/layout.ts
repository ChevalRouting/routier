import type { Edge, Node } from '@xyflow/react'
import { RX, RY } from './graph'

const COLUMN = 280
const ROW = 76
const GAP = 16
const NODE_HEIGHT = 60

type Side = -1 | 1

interface LaidOut {
  nodes: Node[]
  edges: Edge[]
}

interface Placement {
  x: number
  y: number
}

function height(node: Node): number {
  return node.measured?.height ?? (typeof node.height === 'number' ? node.height : NODE_HEIGHT)
}

function width(node: Node): number {
  return node.measured?.width ?? (typeof node.width === 'number' ? node.width : 160)
}

function spanningTree(root: string, edges: Edge[]): Map<string, string[]> {
  const neighbours = new Map<string, string[]>()
  for (const edge of edges) {
    neighbours.set(edge.source, [...(neighbours.get(edge.source) ?? []), edge.target])
    neighbours.set(edge.target, [...(neighbours.get(edge.target) ?? []), edge.source])
  }

  const children = new Map<string, string[]>()
  const seen = new Set([root])
  const queue = [root]
  while (queue.length > 0) {
    const id = queue.shift() as string
    const next = (neighbours.get(id) ?? []).filter((n) => !seen.has(n))
    next.forEach((n) => seen.add(n))
    children.set(id, next)
    queue.push(...next)
  }
  return children
}

function leafCount(id: string, children: Map<string, string[]>): number {
  const kids = children.get(id) ?? []
  return kids.length === 0 ? 1 : kids.reduce((sum, kid) => sum + leafCount(kid, children), 0)
}

function bandHeight(id: string, children: Map<string, string[]>, byId: Map<string, Node>): number {
  const own = Math.max(ROW, height(byId.get(id) as Node) + GAP)
  const kids = children.get(id) ?? []
  if (kids.length === 0) return own
  return Math.max(own, kids.reduce((sum, kid) => sum + bandHeight(kid, children, byId), 0))
}

function place(id: string, depth: number, side: Side, top: number, children: Map<string, string[]>, byId: Map<string, Node>, out: Map<string, Placement>) {
  const band = bandHeight(id, children, byId)
  out.set(id, { x: RX + side * depth * COLUMN, y: top + band / 2 })
  let cursor = top + (band - (children.get(id) ?? []).reduce((sum, kid) => sum + bandHeight(kid, children, byId), 0)) / 2
  for (const kid of children.get(id) ?? []) {
    place(kid, depth + 1, side, cursor, children, byId, out)
    cursor += bandHeight(kid, children, byId)
  }
}

function splitSides(hubs: string[], children: Map<string, string[]>, byId: Map<string, Node>): [string[], string[]] {
  const left: string[] = []
  const right: string[] = []
  let leftWeight = 0
  let rightWeight = 0
  const preferred = (id: string) => (byId.get(id)?.position.x ?? RX) - RX
  const ordered = [...hubs].sort((a, b) => leafCount(b, children) - leafCount(a, children))
  for (const hub of ordered) {
    const weight = leafCount(hub, children)
    const lean = preferred(hub)
    const toLeft = Math.abs(lean) > COLUMN / 2 ? lean < 0 : leftWeight <= rightWeight
    if (toLeft && leftWeight <= rightWeight + weight) {
      left.push(hub)
      leftWeight += weight
    } else {
      right.push(hub)
      rightWeight += weight
    }
  }
  const byOriginalY = (a: string, b: string) => (byId.get(a)?.position.y ?? 0) - (byId.get(b)?.position.y ?? 0)
  return [left.sort(byOriginalY), right.sort(byOriginalY)]
}

function stack(hubs: string[], side: Side, children: Map<string, string[]>, byId: Map<string, Node>, out: Map<string, Placement>) {
  const total = hubs.reduce((sum, hub) => sum + bandHeight(hub, children, byId), 0)
  let cursor = RY - total / 2
  for (const hub of hubs) {
    place(hub, 1, side, cursor, children, byId, out)
    cursor += bandHeight(hub, children, byId)
  }
}

function handles(source: Placement, target: Placement): Pick<Edge, 'sourceHandle' | 'targetHandle'> {
  return target.x >= source.x
    ? { sourceHandle: 'right', targetHandle: 'left-t' }
    : { sourceHandle: 'left', targetHandle: 'right-t' }
}

export function layoutTopology(nodes: Node[], edges: Edge[], root = 'router'): LaidOut {
  const byId = new Map(nodes.map((node) => [node.id, node]))
  if (!byId.has(root)) return { nodes, edges }

  const known = edges.filter((edge) => byId.has(edge.source) && byId.has(edge.target))
  const children = spanningTree(root, known)
  const [left, right] = splitSides(children.get(root) ?? [], children, byId)
  const centres = new Map<string, Placement>([[root, { x: RX, y: RY }]])
  stack(left, -1, children, byId, centres)
  stack(right, 1, children, byId, centres)

  const laidOut = nodes.map((node) => {
    const centre = centres.get(node.id)
    if (!centre) return node
    return { ...node, position: { x: centre.x - width(node) / 2, y: centre.y - height(node) / 2 } }
  })
  const routed = edges.map((edge) => {
    const source = centres.get(edge.source)
    const target = centres.get(edge.target)
    if (!source || !target) return edge
    const fromRoot = edge.source === root || edge.target === root
    return { ...edge, ...handles(source, target), ...(fromRoot ? { label: undefined } : {}) }
  })
  return { nodes: laidOut, edges: routed }
}
