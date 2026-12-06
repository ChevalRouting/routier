import { ConfigFileRow, ServiceConfig, ServiceFormProps, newConfigFileId } from '@/components/services/shared'
import { Button, EntryRow, Input, PreferencesGroup, Row, SwitchRow } from 'cheval-ui'
import { Plus, Trash2 } from 'lucide-react'

export function ServiceForm({ service, rows, onServiceChange, onRowsChange, nameInput, onNameChange }: ServiceFormProps) {
  const set = <K extends keyof ServiceConfig>(key: K, val: ServiceConfig[K]) =>
    onServiceChange({ ...service, [key]: val })

  const addRow = () => onRowsChange([...rows, { id: newConfigFileId(), src: '', dest: '', mode: 644 }])
  const updRow = (id: number, patch: Partial<ConfigFileRow>) =>
    onRowsChange(rows.map((r) => (r.id === id ? { ...r, ...patch } : r)))
  const delRow = (id: number) => onRowsChange(rows.filter((r) => r.id !== id))

  return (
    <div className="space-y-5">
      <PreferencesGroup>
        {onNameChange !== undefined && (
          <EntryRow
            title="Service Name"
            autoFocus
            value={nameInput ?? ''}
            onChange={(e) => onNameChange(e.target.value)}
            placeholder="nginx"
            className="font-mono"
          />
        )}
        <SwitchRow
          title="Enabled"
          subtitle="Start on boot and keep running"
          checked={service.enable}
          onCheckedChange={(v) => set('enable', v)}
        />
        <EntryRow
          title="After"
          value={service.after}
          onChange={(e) => set('after', e.target.value)}
          placeholder="network"
          className="font-mono"
        />
      </PreferencesGroup>

      <PreferencesGroup
        title="Config Files"
        header={
          <Button variant="ghost" size="icon" onClick={addRow} aria-label="Add File" title="Add File">
            <Plus className="h-4 w-4" />
          </Button>
        }
      >
        {rows.length === 0 ? (
          <Row subtitle="No config files" />
        ) : (
          rows.map((row) => (
            <div key={row.id} className="flex items-center gap-2 px-4 py-2">
              <Input
                value={row.src}
                onChange={(e) => updRow(row.id, { src: e.target.value })}
                placeholder="/templates/nginx.conf"
                className="min-w-0 flex-1 font-mono"
              />
              <span className="shrink-0 text-muted-foreground">→</span>
              <Input
                value={row.dest}
                onChange={(e) => updRow(row.id, { dest: e.target.value })}
                placeholder="/etc/nginx/nginx.conf"
                className="min-w-0 flex-1 font-mono"
              />
              <Input
                value={row.mode}
                onChange={(e) => updRow(row.id, { mode: Number(e.target.value) })}
                placeholder="644"
                className="w-14 shrink-0 font-mono"
              />
              <Button
                variant="ghost"
                size="icon"
                className="shrink-0 text-muted-foreground"
                onClick={() => delRow(row.id)}
                aria-label="Remove File"
                title="Remove File"
              >
                <Trash2 className="h-4 w-4" />
              </Button>
            </div>
          ))
        )}
      </PreferencesGroup>
    </div>
  )
}
