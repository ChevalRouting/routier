import type { RenderImportedPrefixList } from '@/api'
import { ListFilter } from 'lucide-react'
import { Button, Dialog, EmptyState, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from 'cheval-ui'

type ImportedPrefixListDialogShape = {
  list: RenderImportedPrefixList
  onClose: () => void
}

export function ImportedPrefixListDialog({ list, onClose }: ImportedPrefixListDialogShape) {
  const entries = [...list.entries].sort((a, b) => a.seq - b.seq)

  return (
    <Dialog
      open
      onClose={onClose}
      title={`Prefix List ${list.name}`}
      description={`Imported from ${list.sources.join(', ')}, edit it on the friend that shares it`}
      size="lg"
      footer={<Button variant="outline" onClick={onClose}>Close</Button>}
    >
      {entries.length === 0 ? (
        <EmptyState icon={<ListFilter />} title="No Entries" />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-16">Seq</TableHead>
              <TableHead className="w-24">Action</TableHead>
              <TableHead>Prefix</TableHead>
              <TableHead className="w-16">GE</TableHead>
              <TableHead className="w-16">LE</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {entries.map((entry) => (
              <TableRow key={entry.seq}>
                <TableCell className="font-mono">{entry.seq}</TableCell>
                <TableCell className={entry.action === 'deny' ? 'font-mono text-danger' : 'font-mono text-success'}>{entry.action}</TableCell>
                <TableCell data-title className="font-mono">{entry.prefix}</TableCell>
                <TableCell className="font-mono text-muted-foreground">{entry.ge || '-'}</TableCell>
                <TableCell className="font-mono text-muted-foreground">{entry.le || '-'}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </Dialog>
  )
}
