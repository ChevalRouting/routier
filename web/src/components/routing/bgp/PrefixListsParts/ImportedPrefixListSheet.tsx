import type { RenderImportedPrefixList } from '@/api'
import { ListFilter } from 'lucide-react'
import { DetailHeader, DetailRow, DetailSection, EmptyState, Sheet } from 'cheval-ui'

type ImportedPrefixListSheetShape = {
  list: RenderImportedPrefixList
  onClose: () => void
}

export function ImportedPrefixListSheet({ list, onClose }: ImportedPrefixListSheetShape) {
  const entries = [...list.entries].sort((a, b) => a.seq - b.seq)

  return (
    <Sheet open onClose={onClose} title={`Prefix List ${list.name}`} inspector dirty={false}>
      <DetailHeader subtitle={`Imported from ${list.sources.join(', ')}, edit it on the friend that shares it`} />
      {entries.length === 0 ? (
        <EmptyState icon={<ListFilter />} title="No Entries" />
      ) : (
        <DetailSection>
          {entries.map((entry) => (
            <DetailRow key={entry.seq} label={`seq ${entry.seq}`} mono>
              <span className={entry.action === 'deny' ? 'text-danger' : 'text-success'}>{entry.action}</span> {entry.prefix}
              {entry.ge ? ` ge ${entry.ge}` : ''}
              {entry.le ? ` le ${entry.le}` : ''}
            </DetailRow>
          ))}
        </DetailSection>
      )}
    </Sheet>
  )
}
