import { EntityRow } from '@/components/ui/EntityRow'
import { Badge, Button, EmptyState, EntryRow, IntegerEntryRow, PreferencesGroup, Sheet, SwitchRow } from 'cheval-ui'
import { Plus, Timer } from 'lucide-react'
import { useState } from 'react'
import { useSectionAction } from './sectionAction'
import { BFDProfile } from './types'

type BFDProfileFormShape = {
  profile: BFDProfile
  onChange: (v: BFDProfile) => void
}

type BFDProfileRowShape = {
  profile: BFDProfile
  onEdit: () => void
  onDelete: () => void
}

type BFDTabShape = {
  profiles: BFDProfile[]
  setProfiles: (v: BFDProfile[]) => void
  onDirty: () => void
}

const MS_UNITS = [{ label: 'ms', factor: 1 }, { label: 's', factor: 1000 }]

export function emptyBFDProfile(): BFDProfile {
  return { name: '' }
}

export function BFDProfileForm({
  profile, onChange,
}: BFDProfileFormShape) {
  const set = (patch: Partial<BFDProfile>) => onChange({ ...profile, ...patch })
  const num = (key: keyof BFDProfile) => (v: number | null) => set({ [key]: v ?? undefined })

  return (
    <PreferencesGroup>
      <EntryRow title="Profile Name" autoFocus value={profile.name} onChange={(e) => set({ name: e.target.value })} placeholder="fast" className="font-mono" />
      <IntegerEntryRow optional title="Detect Multiplier" value={profile.detect_multiplier ?? null} onValueChange={num('detect_multiplier')} placeholder="3" min={2} max={255} />
      <IntegerEntryRow optional title="Minimum TTL" value={profile.minimum_ttl ?? null} onValueChange={num('minimum_ttl')} placeholder="254" min={1} max={254} />
      <IntegerEntryRow optional title="Receive Interval" value={profile.receive_interval ?? null} onValueChange={num('receive_interval')} placeholder="300" min={10} max={60000} units={MS_UNITS} />
      <IntegerEntryRow optional title="Transmit Interval" value={profile.transmit_interval ?? null} onValueChange={num('transmit_interval')} placeholder="300" min={10} max={60000} units={MS_UNITS} />
      <SwitchRow title="Echo Mode" checked={!!profile.echo_mode} onCheckedChange={(v) => set({ echo_mode: v })} />
      <SwitchRow title="Passive Mode" checked={!!profile.passive_mode} onCheckedChange={(v) => set({ passive_mode: v })} />
    </PreferencesGroup>
  )
}

export function BFDProfileRow({
  profile, onEdit, onDelete,
}: BFDProfileRowShape) {
  const timers: string[] = []
  if (profile.detect_multiplier) timers.push(`×${profile.detect_multiplier}`)
  if (profile.receive_interval) timers.push(`rx ${profile.receive_interval}ms`)
  if (profile.transmit_interval) timers.push(`tx ${profile.transmit_interval}ms`)
  return (
    <EntityRow title={profile.name} onOpen={onEdit} onRemove={onDelete} removeLabel="Remove Profile">
      {timers.length > 0
        ? timers.map((t) => <Badge key={t} variant="outline" className="font-mono">{t}</Badge>)
        : <span className="text-muted-foreground">Default timers</span>}
      {profile.echo_mode && <Badge variant="secondary">echo</Badge>}
      {profile.passive_mode && <Badge variant="secondary">passive</Badge>}
    </EntityRow>
  )
}

export function BFDTab({
  profiles, setProfiles, onDirty,
}: BFDTabShape) {
  const [openIdx, setOpenIdx] = useState<number | null>(null)
  const [formDraft, setFormDraft] = useState<BFDProfile | null>(null)

  const update = (next: BFDProfile[]) => { setProfiles(next); onDirty() }

  const handleAddNew = () => { setFormDraft(emptyBFDProfile()); setOpenIdx(-1) }
  const handleCommitNew = () => {
    if (!formDraft) return
    update([...profiles, formDraft])
    setOpenIdx(null); setFormDraft(null)
  }
  const handleCloseSheet = () => { setOpenIdx(null); setFormDraft(null) }
  const remove = (idx: number) => {
    update(profiles.filter((_, i) => i !== idx))
    if (openIdx === idx) handleCloseSheet()
  }

  const isAdding = openIdx === -1
  const openProfile = openIdx !== null && openIdx >= 0 ? profiles[openIdx] : null
  const sheetTitle = isAdding ? 'Add BFD Profile' : (openProfile?.name || 'BFD Profile')

  useSectionAction('Add Profile…', handleAddNew)

  return (
    <>
      {profiles.length === 0 ? (
        <EmptyState
          icon={<Timer />}
          title="No BFD Profiles"
          action={<Button variant="suggested" onClick={handleAddNew}><Plus className="h-4 w-4" aria-hidden="true" />Add Profile…</Button>}
        />
      ) : (
        <PreferencesGroup title="Profiles">
          {profiles.map((p, idx) => (
            <BFDProfileRow
              key={idx}
              profile={p}
              onEdit={() => setOpenIdx(idx)}
              onDelete={() => remove(idx)}
            />
          ))}
        </PreferencesGroup>
      )}

      <Sheet
        open={openIdx !== null}
        onClose={handleCloseSheet}
        title={sheetTitle}
        dirty={isAdding ? undefined : false}
        footer={isAdding && (
          <>
            <Button variant="outline" onClick={handleCloseSheet}>Cancel</Button>
            <Button variant="suggested" onClick={handleCommitNew}>Add Profile</Button>
          </>
        )}
      >
        {openIdx !== null && (isAdding ? formDraft : openProfile) && (
          <BFDProfileForm
            profile={isAdding ? formDraft! : openProfile!}
            onChange={isAdding ? setFormDraft : (u) => update(profiles.map((p, i) => i === openIdx ? u : p))}
          />
        )}
      </Sheet>
    </>
  )
}
