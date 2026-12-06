import type { TypesMacroInfo as MacroInfo } from '@/api'
import { ApplyDialog } from '@/components/macros/ApplyDialog'
import { api } from '@/lib/client'
import { useDataVersion } from '@/lib/dataVersion'
import { useFetch } from '@/lib/useFetch'
import { AlertDialog, Badge, Button, EmptyState, MenuButton, PageHeader, ReloadButton, Spinner, Table, TableBody, TableCell, TableHead, TableHeader, TableRow, type MenuSections } from 'cheval-ui'
import { Boxes, CloudOff, Ellipsis, Play, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

export default function Macros() {
  const { data: macros, isLoading, error, reload } = useFetch(() => api.apiMacrosGet())
  const { bump } = useDataVersion()
  const [applyTarget, setApplyTarget] = useState<MacroInfo | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<MacroInfo | null>(null)
  const [deleting, setDeleting] = useState(false)

  const handleDelete = async () => {
    if (!deleteTarget) return
    setDeleting(true)
    try {
      await api.apiMacrosIdDelete({ id: deleteTarget.id })
      toast.success(`Macro "${deleteTarget.name}" deleted`)
      setDeleteTarget(null)
      reload()
    } catch (err: unknown) {
      toast.error((err as Error).message || 'Failed to delete macro')
    } finally {
      setDeleting(false)
    }
  }

  const menuFor = (m: MacroInfo): MenuSections => [
    [{ key: 'apply', label: 'Apply…', icon: Play, onSelect: () => setApplyTarget(m) }],
    [{ key: 'delete', label: 'Delete…', icon: Trash2, destructive: true, onSelect: () => setDeleteTarget(m) }],
  ]

  return (
    <div className="space-y-6">
      <PageHeader
        title="Macros"
        action={<ReloadButton onClick={reload} />}
      />

      {isLoading && <Spinner />}
      {error && <EmptyState icon={<CloudOff />} title="Could Not Load Macros" message={error} action={<Button onClick={() => void reload()}>Retry</Button>} />}

      {!isLoading && !error && macros !== null && (
        macros.length === 0
          ? (
            <EmptyState
              className="max-w-2xl mx-auto"
              icon={<Boxes />}
              title="No Macros"
              message="Use Save as Macro… in the draft banner"
            />
          )
          : (
            <Table inset>
              <TableHeader>
                <TableRow>
                  <TableHead>Name</TableHead>
                  <TableHead priority={2}>Sections</TableHead>
                  <TableHead priority={3}>Created</TableHead>
                  <TableHead priority={4}>Applied</TableHead>
                  <TableHead className="w-[1%]"><span className="sr-only">Actions</span></TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {macros.map((m) => (
                  <TableRow key={m.id} openLabel={`Apply ${m.name}`} onClick={() => setApplyTarget(m)} rowMenu={menuFor(m)}>
                    <TableCell data-title>
                      <div className="font-medium">{m.name}</div>
                      {m.description && <div className="text-xs text-muted-foreground">{m.description}</div>}
                    </TableCell>
                    <TableCell>
                      <div className="flex flex-wrap gap-1">
                        {(m.sections ?? []).map((s) => (
                          <Badge key={s} variant="secondary" className="font-mono">{s}</Badge>
                        ))}
                      </div>
                    </TableCell>
                    <TableCell className="text-muted-foreground">{m.created_by} · {new Date(m.created_at).toLocaleDateString()}</TableCell>
                    <TableCell className="text-muted-foreground tabular-nums">{m.apply_count > 0 ? `${m.apply_count}×` : '-'}</TableCell>
                    <TableCell className="w-[1%] whitespace-nowrap text-right">
                      <MenuButton label={`Actions for ${m.name}`} tooltip="Actions" sections={menuFor(m)} align="end">
                        <Ellipsis className="h-4 w-4" aria-hidden="true" />
                      </MenuButton>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          )
      )}

      {applyTarget && (
        <ApplyDialog
          macro={applyTarget}
          onClose={() => setApplyTarget(null)}
          onApplied={() => { reload(); bump() }}
        />
      )}

      {deleteTarget && (
        <AlertDialog
          open
          onCancel={() => setDeleteTarget(null)}
          onConfirm={handleDelete}
          title={`Delete "${deleteTarget.name}"?`}
          description="Applied configs are not affected"
          confirmLabel="Delete"
          cancelLabel="Cancel"
          destructive
          busy={deleting}
        />
      )}
    </div>
  )
}
