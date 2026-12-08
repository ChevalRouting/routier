import { ForwardRows } from '@/components/dns-config/ForwardRows'
import { ListenBuilder } from '@/components/dns-config/ListenBuilder'
import { DnsServerData, DnsSet, IfaceData, listenOptions, MODE_INFERRED, MODES } from '@/components/dns-config/shared'
import { ChoiceRow, ComboRow, EntryRow, IntegerEntryRow, PreferencesGroup, SwitchRow, TagInput } from 'cheval-ui'
import type { ChangeEvent } from 'react'

type ResolverSettingsShape = {
  cfg: DnsServerData
  set: DnsSet
  ifaces: Record<string, IfaceData>
  ifaceNames: string[]
  vrrpIfaces: string[]
}

export function ResolverSettings({ cfg, set, ifaces, ifaceNames, vrrpIfaces }: ResolverSettingsShape) {
  const handleDisableAutoRules = (disabled: boolean) => set('disable_auto_rules', disabled || undefined)
  const handleQuerySource = (event: ChangeEvent<HTMLInputElement>) => set('query_source', event.target.value.trim() || undefined)
  const handleQuerySourceV6 = (event: ChangeEvent<HTMLInputElement>) => set('query_source_v6', event.target.value.trim() || undefined)
  const listensOnVIP = (cfg.listen ?? []).some((l) => l.startsWith('vips('))

  return (
    <div className="space-y-6">
      <PreferencesGroup>
        <SwitchRow title="DNS Server" subtitle="Runs a local BIND name server" checked={!!cfg.enabled} onCheckedChange={(v) => set('enabled', v || undefined)} />
        <ChoiceRow
          title="Mode"
          help="authoritative answers only for its own zones"
          value={cfg.mode ?? MODE_INFERRED}
          choices={MODES.map((m) => ({ value: m, label: m === MODE_INFERRED ? 'inferred from config' : m }))}
          onChange={(v) => set('mode', v === MODE_INFERRED ? undefined : v)}
        />
        <IntegerEntryRow title="Port" optional min={1} max={65535} value={cfg.port} onValueChange={(v) => set('port', v ?? undefined)} placeholder="53" />
        <SwitchRow title="Validate DNSSEC" subtitle="Internal domains are exempt" checked={!!cfg.dnssec} onCheckedChange={(v) => set('dnssec', v || undefined)} />
        <SwitchRow title="Log Queries" subtitle="Needed for the live query stream" checked={!!cfg.log_queries} onCheckedChange={(v) => set('log_queries', v || undefined)} />
      </PreferencesGroup>

      <PreferencesGroup title="Listening">
        <ComboRow
          title="Listen Addresses"
          subtitle={listensOnVIP ? 'Enables ip_nonlocal_bind so BIND can bind the VRRP address while BACKUP' : 'iface() and vips() survive an interface being renumbered'}
        >
          <ListenBuilder value={cfg.listen ?? []} options={listenOptions(ifaces ?? {}, vrrpIfaces)} onChange={(v) => set('listen', v.length ? v : undefined)} />
        </ComboRow>
        <TagInput title="Allowed Clients" help="Required, also scopes the firewall rule" values={cfg.allow_from ?? []} onChange={(v) => set('allow_from', v.length ? v : undefined)} placeholder="10.0.0.0/24" mono />
      </PreferencesGroup>

      <PreferencesGroup title="Firewall">
        <SwitchRow title="Automatic Firewall Rules" checked={!cfg.disable_auto_rules} onCheckedChange={(v) => handleDisableAutoRules(!v)} />
        {!cfg.disable_auto_rules && (
          <TagInput title="Open on Interfaces"
              values={cfg.allow_inbound ?? []}
              onChange={(v) => set('allow_inbound', v)}
              suggestions={ifaceNames}
              validate={(v) => (ifaceNames.includes(v) ? null : 'Unknown interface')}
              placeholder={ifaceNames[0] ?? 'eth0'}
              mono />
        )}
      </PreferencesGroup>

      <PreferencesGroup title="Upstream">
        <TagInput title="Upstreams" values={cfg.upstreams ?? []} onChange={(v) => set('upstreams', v.length ? v : undefined)} placeholder="1.1.1.1" mono />
        <EntryRow title="Query Source (IPv4)" value={cfg.query_source ?? ''} onChange={handleQuerySource} placeholder="Optional" help="Source address for upstream queries" className="font-mono" />
        <EntryRow title="Query Source (IPv6)" value={cfg.query_source_v6 ?? ''} onChange={handleQuerySourceV6} placeholder="Optional" help="Source address for upstream queries" className="font-mono" />
      </PreferencesGroup>

      <ForwardRows forwards={cfg.forward ?? []} onChange={(f) => set('forward', f.length ? f : undefined)} />
    </div>
  )
}
