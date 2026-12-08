import type { ConfigFlowWatch as FlowWatch, ConfigReportsConfig as ReportsConfig } from '@/api'
import { fmtMbps, ordinal } from '@/components/reports/reportFormat'
import { EntityRow } from '@/components/ui/EntityRow'
import { Button, IntegerEntryRow, PreferencesGroup, SwitchRow } from 'cheval-ui'
import { Plus } from 'lucide-react'
import { useState } from 'react'
import { WatchSheet } from './WatchSheet'

type ReportSettingsShape = {
  reports: ReportsConfig
  interfaces: string[]
  flowsEnabled: boolean
  onChange: (next: ReportsConfig) => void
}

type EditingShape = { index: number | null; watch: FlowWatch }

const NEW_WATCH: FlowWatch = { name: '', interface: '' }

function watchSummary(watch: FlowWatch): string {
  const target = watch.peer ? `${watch.interface} ↔ ${watch.peer}` : watch.interface
  if (!watch.limit_mbps) return target
  const thresholds = watch.thresholds && watch.thresholds.length > 0 ? watch.thresholds : [100]
  return `${target}, ${fmtMbps(watch.limit_mbps)} at the ${ordinal(watch.percentile || 95)} percentile, alerts at ${thresholds.join(', ')} %`
}

export function ReportSettings({ reports, interfaces, flowsEnabled, onChange }: ReportSettingsShape) {
  const [editing, setEditing] = useState<EditingShape | null>(null)
  const watches = reports.watches ?? []
  const enabled = !!(reports.daily || reports.weekly || reports.monthly)

  const patch = (next: Partial<ReportsConfig>) => onChange({ ...reports, ...next })

  const saveWatch = (watch: FlowWatch) => {
    if (!editing) return
    const next = editing.index === null ? [...watches, watch] : watches.map((w, i) => (i === editing.index ? watch : w))
    patch({ watches: next })
    setEditing(null)
  }

  const removeWatch = (index: number) => patch({ watches: watches.filter((_, i) => i !== index) })
  const takenNames = watches.filter((_, i) => i !== editing?.index).map((w) => w.name)

  return (
    <>
      <PreferencesGroup title="Traffic Reports" description="Listed in Monitoring › Network › Reports and mailed to the notification recipients">
        <SwitchRow title="Daily" checked={!!reports.daily} onCheckedChange={(v) => patch({ daily: v })} />
        <SwitchRow title="Weekly" checked={!!reports.weekly} onCheckedChange={(v) => patch({ weekly: v })} />
        <SwitchRow title="Monthly" checked={!!reports.monthly} onCheckedChange={(v) => patch({ monthly: v })} />
      </PreferencesGroup>

      {enabled && (
        <PreferencesGroup>
          <IntegerEntryRow
            title="Hour"
            help="Local time the previous period is reported, 0 to 23"
            optional
            min={0}
            max={23}
            value={reports.hour ?? null}
            onValueChange={(v) => patch({ hour: v ?? undefined })}
            placeholder="7"
            suffix={<span className="text-xs text-muted-foreground">h</span>}
          />
          <IntegerEntryRow
            title="Top Entries"
            help="Speakers, pairs and services per list, up to 50"
            optional
            min={1}
            max={50}
            value={reports.top || null}
            onValueChange={(v) => patch({ top: v ?? undefined })}
            placeholder="10"
          />
        </PreferencesGroup>
      )}

      <PreferencesGroup
        title="Watched Flows"
        description="Shown in Monitoring › Network › Traffic and in every report"
        header={(
          <Button variant="ghost" size="icon" onClick={() => setEditing({ index: null, watch: NEW_WATCH })} aria-label="Add Watched Flow…" title="Add Watched Flow…">
            <Plus className="h-4 w-4" />
          </Button>
        )}
      >
        {watches.map((watch, index) => (
          <EntityRow key={`${watch.name}-${index}`} title={watch.name} mono={false} onOpen={() => setEditing({ index, watch })} onRemove={() => removeWatch(index)} removeLabel="Remove Watched Flow">
            <span className="break-all text-right font-mono text-xs text-muted-foreground">{watchSummary(watch)}</span>
          </EntityRow>
        ))}
      </PreferencesGroup>

      <WatchSheet
        watch={editing?.watch ?? null}
        isNew={editing?.index === null}
        interfaces={interfaces}
        takenNames={takenNames}
        flowsEnabled={flowsEnabled}
        onClose={() => setEditing(null)}
        onSave={saveWatch}
      />
    </>
  )
}
