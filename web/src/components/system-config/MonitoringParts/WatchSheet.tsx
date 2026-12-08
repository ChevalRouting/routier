import type { ConfigFlowWatch as FlowWatch } from '@/api'
import { Button, ComboRow, EntryRow, IntegerEntryRow, PreferencesGroup, Select, SelectContent, SelectItem, SelectTrigger, SelectValue, Sheet, TagInput } from 'cheval-ui'
import { useEffect, useState } from 'react'

const NO_PEER = '__none__'

type WatchSheetShape = {
  watch: FlowWatch | null
  isNew: boolean
  interfaces: string[]
  takenNames: string[]
  flowsEnabled: boolean
  onClose: () => void
  onSave: (watch: FlowWatch) => void
}

function validateThreshold(value: string): string | null {
  const n = Number(value)
  return Number.isInteger(n) && n >= 1 && n <= 200 ? null : 'Enter a percentage from 1 to 200'
}

function normalizeThresholds(values: string[]): number[] {
  return [...new Set(values.map(Number).filter((n) => Number.isInteger(n) && n >= 1 && n <= 200))].sort((a, b) => a - b)
}

function cleanWatch(draft: FlowWatch): FlowWatch {
  const limit = draft.limit_mbps && draft.limit_mbps > 0 ? draft.limit_mbps : undefined
  const thresholds = limit && draft.thresholds && draft.thresholds.length > 0 ? draft.thresholds : undefined
  return { name: draft.name.trim(), interface: draft.interface, peer: draft.peer || undefined, limit_mbps: limit, thresholds }
}

export function WatchSheet({ watch, isNew, interfaces, takenNames, flowsEnabled, onClose, onSave }: WatchSheetShape) {
  const [draft, setDraft] = useState<FlowWatch>({ name: '', interface: '' })

  useEffect(() => {
    if (watch) setDraft(watch)
  }, [watch])

  const patch = (next: Partial<FlowWatch>) => setDraft((prev) => ({ ...prev, ...next }))
  const name = draft.name.trim()
  const nameError = name !== '' && takenNames.includes(name) ? 'Another watched flow uses this name' : null
  const peerError = draft.peer && draft.peer === draft.interface ? 'Pick a different interface' : null
  const valid = name !== '' && !nameError && draft.interface !== '' && !peerError
  const choices = interfaces.includes(draft.interface) || !draft.interface ? interfaces : [draft.interface, ...interfaces]
  const peerChoices = draft.peer && !choices.includes(draft.peer) ? [draft.peer, ...choices] : choices
  const hasLimit = !!draft.limit_mbps && draft.limit_mbps > 0

  const handleSave = () => { if (valid) onSave(cleanWatch(draft)) }

  return (
    <Sheet
      open={watch !== null}
      onClose={onClose}
      title={isNew ? 'Add Watched Flow' : `Watched Flow ${watch?.name ?? ''}`}
      footer={(
        <>
          <Button variant="outline" onClick={onClose}>Cancel</Button>
          <Button variant="suggested" onClick={handleSave} disabled={!valid}>{isNew ? 'Add' : 'Save'}</Button>
        </>
      )}
    >
      <div className="space-y-6">
        <PreferencesGroup>
          <EntryRow title="Name" value={draft.name} onChange={(e) => patch({ name: e.target.value })} placeholder="Internet uplink" error={nameError} autoFocus />
          <ComboRow title="Interface">
            <Select value={draft.interface || undefined} onValueChange={(v) => patch({ interface: v })}>
              <SelectTrigger className="font-mono" aria-label="Interface"><SelectValue placeholder="Select interface" /></SelectTrigger>
              <SelectContent>
                {choices.map((i) => <SelectItem key={i} value={i} className="font-mono">{i}</SelectItem>)}
              </SelectContent>
            </Select>
          </ComboRow>
          <ComboRow title="Peer" subtitle={flowsEnabled ? 'Counts only traffic between both interfaces, from sampled flows' : 'Needs sFlow sampling to be enabled'} error={peerError}>
            <Select value={draft.peer || NO_PEER} onValueChange={(v) => patch({ peer: v === NO_PEER ? undefined : v })} disabled={!flowsEnabled && !draft.peer}>
              <SelectTrigger className="font-mono" aria-label="Peer"><SelectValue /></SelectTrigger>
              <SelectContent>
                <SelectItem value={NO_PEER}>None (all traffic)</SelectItem>
                {peerChoices.filter((i) => i !== draft.interface).map((i) => <SelectItem key={i} value={i} className="font-mono">{i}</SelectItem>)}
              </SelectContent>
            </Select>
          </ComboRow>
        </PreferencesGroup>

        <PreferencesGroup title="Billing">
          <IntegerEntryRow
            title="Percentile"
            help="Percentile of the 5-minute rates used for the limit and reports"
            optional
            min={1}
            max={100}
            value={draft.percentile ?? null}
            onValueChange={(v) => patch({ percentile: v ?? undefined })}
            placeholder="95"
          />
          <IntegerEntryRow
            title="Limit"
            optional
            min={1}
            value={draft.limit_mbps ?? null}
            onValueChange={(v) => patch({ limit_mbps: v ?? undefined })}
            placeholder="No limit"
            suffix={<span className="text-xs text-muted-foreground">Mbit/s</span>}
          />
          {hasLimit && (
            <TagInput
              title="Alert Thresholds"
              label="Alert Thresholds"
              help="Percent of the limit; empty alerts at 100 %"
              values={(draft.thresholds ?? []).map(String)}
              onChange={(v) => patch({ thresholds: normalizeThresholds(v) })}
              validate={validateThreshold}
              placeholder="90"
              mono
            />
          )}
        </PreferencesGroup>
      </div>
    </Sheet>
  )
}
