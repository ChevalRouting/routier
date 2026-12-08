import { ZoneTransfers } from '@/components/dns-config/ZoneTransfers'
import { RecordRows } from '@/components/dns-config/RecordRows'
import { DnsZone, impliedZoneRecords } from '@/components/dns-config/shared'
import { TagInput, PreferencesGroup, EntryRow, IntegerEntryRow, Row } from 'cheval-ui'

type ZoneEditorShape = {
  zone: DnsZone
  onChange: (z: DnsZone) => void
  zones?: DnsZone[]
  onZonesChange?: (z: DnsZone[]) => void
}

export function ZoneEditor({ zone, onChange, zones, onZonesChange }: ZoneEditorShape) {
  const secondary = (zone.primaries ?? []).length > 0
  const soa = zone.soa ?? {}
  const implied = impliedZoneRecords(zone)
  const glueMissing = (zone.nameservers ?? []).some((ns) => {
    const norm = (s: string) => s.replace(/\.$/, '').toLowerCase()
    if (!norm(ns).endsWith(norm(zone.name))) return false
    return !(zone.records ?? []).some((r) => {
      const owner = r.name === '@' ? norm(zone.name) : norm(r.name).endsWith(norm(zone.name)) ? norm(r.name) : `${norm(r.name)}.${norm(zone.name)}`
      return owner === norm(ns) && (r.type === 'A' || r.type === 'AAAA')
    })
  })

  return (
    <div className="space-y-6">
      <PreferencesGroup
        description={glueMissing ? 'A nameserver inside this zone has no A or AAAA record; the zone does not load without one' : undefined}
      >
        <EntryRow title="Zone" value={zone.name} onChange={(e) => onChange({ ...zone, name: e.target.value })} className="font-mono" />
        <EntryRow title="Label" value={zone.label ?? ''} onChange={(e) => onChange({ ...zone, label: e.target.value || undefined })} placeholder="Shown instead of the zone name" />
        <IntegerEntryRow title="Default TTL (s)" optional min={0} value={zone.ttl} onValueChange={(v) => onChange({ ...zone, ttl: v ?? undefined })} placeholder="3600" />
        <EntryRow title="SOA E-Mail" value={soa.email ?? ''} onChange={(e) => onChange({ ...zone, soa: { ...soa, email: e.target.value || undefined } })} placeholder="hostmaster@example.net" className="font-mono" />
        <TagInput title="Nameservers" label="Nameservers" values={zone.nameservers ?? []} onChange={(v) => onChange({ ...zone, nameservers: v.length ? v : undefined })} placeholder="ns1.example.net." mono />
      </PreferencesGroup>

        <ZoneTransfers key={zone.name} zone={zone} onChange={onChange} />

        {!secondary && (
          <div className="space-y-2">
            <h2 className="text-sm font-semibold">Records</h2>
            {implied.length > 0 && (
              <PreferencesGroup description="Nameservers inside this zone need A or AAAA glue records">
                {implied.map((r, k) => (
                  <Row
                    key={k}
                    title={<span className="font-mono">{r.name} {r.type}</span>}
                    subtitle={<span className="font-mono break-all">{r.value}</span>}
                  >
                    <span className="text-muted-foreground">Automatic</span>
                  </Row>
                ))}
              </PreferencesGroup>
            )}
            <RecordRows
              records={zone.records ?? []}
              onChange={(r) => onChange({ ...zone, records: r.length ? r : undefined })}
              zoneName={zone.name}
              zones={zones}
              onZonesChange={onZonesChange}
            />
          </div>
        )}
    </div>
  )
}
