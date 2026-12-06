import { StateChip, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { BGPPeerGroup } from './bgpPeers'

type BGPPeerSessionsShape = { peer: BGPPeerGroup }

export function BGPPeerSessions({ peer }: BGPPeerSessionsShape) {
  return (
    <TableGroup title={`Sessions (${peer.sessions.length})`}>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Neighbor</TableHead>
            <TableHead priority={2}>Interface</TableHead>
            <TableHead>Remote AS</TableHead>
            <TableHead>State</TableHead>
            <TableHead priority={3}>Uptime</TableHead>
            <TableHead className="text-right">Prefixes</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {peer.sessions.map(({ neighbor, iface, status }) => (
            <TableRow key={neighbor.address}>
              <TableCell data-title>
                <div className="font-mono">{neighbor.address}</div>
                {neighbor.description && <div className="text-muted-foreground">{neighbor.description}</div>}
              </TableCell>
              <TableCell className="font-mono text-muted-foreground">{iface ?? '-'}</TableCell>
              <TableCell className="font-mono">AS{neighbor.remote_asn}</TableCell>
              <TableCell>{status ? <StateChip state={status.state} /> : '-'}</TableCell>
              <TableCell className="font-mono text-muted-foreground">{status?.uptime || '-'}</TableCell>
              <TableCell className="text-right font-mono">{status?.prefixes ?? '-'}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </TableGroup>
  )
}
