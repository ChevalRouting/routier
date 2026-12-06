import { BGPNeighbor } from '../types'

export function emptyNeighbor(): BGPNeighbor {
  return { address: '', remote_asn: 0, address_families: {} }
}

export { BGPNeighborsPanel } from './NeighborsParts/BGPNeighborsPanel'
export { NeighborAFEditor } from './NeighborsParts/NeighborAFEditor'
export { NeighborForm } from './NeighborsParts/NeighborForm'
