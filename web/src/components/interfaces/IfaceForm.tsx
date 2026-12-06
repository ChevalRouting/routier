import { Bond, BOND_HASH_POLICIES, BOND_LACP_RATES, BOND_MODES, emptyBond, emptyVxlan, Iface, IFACE_TYPES, IfaceFormProps, matchNic, MemberPicker, nicLabel, nicSelector, NicSelect, selectorLabel, TUNNEL_MODES, Vxlan } from '@/components/interfaces/shared'
import { checkInterfaceAddress, checkIP, checkMulticastIP } from '@/lib/validate'
import { ChoiceRow, ComboRow, EntryRow, IntegerEntryRow, PreferencesGroup, SwitchRow, TagInput } from 'cheval-ui'

const plain = (values: string[]) => values.map((value) => ({ value, label: value }))

export function IfaceForm({ name, iface, vrfNames, parents, transports = [], nics, onChange, onNameChange }: IfaceFormProps) {
  const isVirtual = iface.type === 'dummy' || iface.type === 'bridge' || iface.type === 'vxlan' || iface.type === 'bond' || iface.type === 'vxlan-bridge' || iface.type === 'vnet'
  const isDummy = iface.type === 'dummy'
  const isVxlanBridge = iface.type === 'vxlan-bridge'
  const isVnet = iface.type === 'vnet'
  const isVxlan = iface.type === 'vxlan'
  const isBond = iface.type === 'bond'
  const isVlan = iface.type === 'vlan'
  const isTunnel = iface.type === 'tunnel'
  const selectedNic = matchNic(nics, iface, name)
  const parentOptions = parents.filter((p) => p !== name)

  const set = <K extends keyof Iface>(key: K, val: Iface[K]) =>
    onChange({ ...iface, [key]: val })

  const setVxlan = (patch: Partial<Vxlan>) =>
    onChange({ ...iface, vxlan: { ...(iface.vxlan ?? emptyVxlan()), ...patch } })

  const setBond = (patch: Partial<Bond>) =>
    onChange({ ...iface, bond: { ...(iface.bond ?? emptyBond()), ...patch } })

  const hasBridge = !!iface.bridge
  const toggleBridge = () => {
    if (hasBridge) {
      const { bridge: _b, ...rest } = iface
      onChange(rest as Iface)
    } else {
      onChange({ ...iface, bridge: { members: [], stp: false } })
    }
  }

  return (
    <div className="space-y-5">
      <PreferencesGroup>
        {onNameChange !== undefined && (
          <EntryRow
            title="Name"
            autoFocus
            value={name}
            onChange={(e) => onNameChange(e.target.value)}
            placeholder="eth0"
            className="font-mono"
          />
        )}
        <ChoiceRow
          title="Type"
          value={iface.type || 'physical'}
          choices={IFACE_TYPES}
          onChange={(v) => onChange({
              ...iface,
              type: v === 'physical' ? undefined : v,
            vxlan: v === 'vxlan-bridge' ? { vni: 0, local: iface.vxlan?.local, vtep: iface.vxlan?.vtep, port: iface.vxlan?.port } : v === 'vxlan' ? (iface.vxlan ?? emptyVxlan()) : undefined,
            vnet: v === 'vnet' ? (iface.vnet ?? { vni: 0, vlan: 0 }) : undefined,
            bond: v === 'bond' ? (iface.bond ?? emptyBond()) : undefined,
            vlan: v === 'vlan' ? (iface.vlan ?? { id: 0 }) : undefined,
            bridge: v === 'vxlan-bridge' || v === 'vxlan' || v === 'tunnel' || v === 'bond' || v === 'vlan' ? undefined : iface.bridge,
            mode: v === 'tunnel' ? (iface.mode ?? 'gre') : undefined,
            select: (v === 'vlan') !== (iface.type === 'vlan') ? '' : iface.select,
            })}
        />
        {!isVirtual && !isTunnel && !isVlan && (
          <ChoiceRow
            title="Physical Device"
            value={selectedNic?.name ?? iface.select ?? ''}
            choices={[
              { value: '', label: '- select a device -', disabled: true },
              ...(iface.select && !selectedNic ? [{ value: iface.select, label: iface.select }] : []),
              ...nics.map((nic) => ({ value: nic.name, label: nicLabel(nic) })),
            ]}
            onChange={(v) => set('select', nicSelector(nics.find((n) => n.name === v) ?? { name: v }))}
          />
        )}
        {isVlan && (
          <ComboRow title={isVnet ? 'VXLAN Bridge' : 'Parent Interface'}>
            <NicSelect value={iface.select || ''} nics={[]} extra={parentOptions} placeholder="- select a parent -" onChange={(v) => set('select', v)} />
          </ComboRow>
        )}
        {isVnet && (
          <ChoiceRow
            title="VXLAN Bridge"
            value={iface.select || ''}
            choices={[{ value: '', label: 'Select a transport', disabled: true }, ...plain(transports)]}
            onChange={(v) => set('select', v)}
          />
        )}
        <IntegerEntryRow
          title={isVxlanBridge ? 'Overlay MTU' : 'MTU (0 = auto)'}
          optional
          min={0}
          max={65535}
          value={iface.mtu || null}
          onValueChange={(v) => set('mtu', v ?? 0)}
          placeholder="0"
        />
        {!isVxlanBridge && (
          <ChoiceRow
            title="VRF"
            value={iface.vrf || ''}
            choices={[{ value: '', label: '- none -' }, ...plain(vrfNames)]}
            onChange={(v) => onChange({ ...iface, vrf: v || undefined })}
          />
        )}
      </PreferencesGroup>

      {isTunnel && (
        <PreferencesGroup title="Tunnel">
          <ChoiceRow title="Mode" value={iface.mode || 'gre'} choices={plain(TUNNEL_MODES)} onChange={(v) => set('mode', v)} />
          <IntegerEntryRow title="TTL (0 = inherit)" optional min={0} max={255} value={iface.ttl || null} onValueChange={(v) => set('ttl', v ?? 0)} placeholder="0" />
          <EntryRow title="Local Endpoint" value={iface.local ?? ''} onChange={(e) => set('local', e.target.value)} placeholder="203.0.113.1" className="font-mono" />
          <EntryRow title="Remote Endpoint" value={iface.remote ?? ''} onChange={(e) => set('remote', e.target.value)} placeholder="203.0.113.2" className="font-mono" />
        </PreferencesGroup>
      )}

      {isVxlan && (
        <PreferencesGroup title="VXLAN">
          <SwitchRow
            title="External (collect metadata)"
            subtitle="Receive every VNI on the UDP port; the VNI comes from tunnel metadata. Only one per port unless VNI filter is on."
            checked={!!iface.vxlan?.external}
            onCheckedChange={(v) => setVxlan(v ? { external: true, vni: 0 } : { external: undefined, vnifilter: undefined })}
          />
          {iface.vxlan?.external && (
            <SwitchRow
              title="VNI Filter"
              subtitle="Let several external devices share the UDP port, each filtering its own VNIs"
              checked={!!iface.vxlan?.vnifilter}
              onCheckedChange={(v) => setVxlan({ vnifilter: v || undefined })}
            />
          )}
          {!iface.vxlan?.external && (
            <IntegerEntryRow
              title="VNI"
              min={1}
              max={16777215}
              value={iface.vxlan?.vni ?? 0}
              onValueChange={(v) => setVxlan({ vni: v })}
              placeholder="100"
            />
          )}
          <EntryRow title="Local Address" value={iface.vxlan?.local ?? ''} onChange={(e) => setVxlan({ local: e.target.value || undefined })} placeholder="192.0.2.1" className="font-mono" error={checkIP(iface.vxlan?.local ?? '')} />
          <EntryRow title="Remote Address" value={iface.vxlan?.remote ?? ''} onChange={(e) => setVxlan({ remote: e.target.value || undefined })} placeholder="192.0.2.2" className="font-mono" error={iface.vxlan?.group ? 'Remote and group are mutually exclusive' : checkIP(iface.vxlan?.remote ?? '')} />
          <EntryRow title="Multicast Group" value={iface.vxlan?.group ?? ''} onChange={(e) => setVxlan({ group: e.target.value || undefined })} placeholder="239.1.1.1" className="font-mono" error={iface.vxlan?.remote ? 'Remote and group are mutually exclusive' : checkMulticastIP(iface.vxlan?.group ?? '')} />
          <EntryRow title="VTEP Interface" value={iface.vxlan?.vtep ?? ''} onChange={(e) => setVxlan({ vtep: e.target.value || undefined })} placeholder="underlay" className="font-mono" />
          <IntegerEntryRow title="UDP Port (0 = 4789)" optional min={1} max={65535} value={iface.vxlan?.port || null} onValueChange={(v) => setVxlan({ port: v || undefined })} placeholder="4789" />
          <SwitchRow
            title="MAC Learning"
            subtitle="Enabled by default; EVPN fabrics commonly disable it"
            checked={iface.vxlan?.learning !== false}
            onCheckedChange={(v) => setVxlan({ learning: v })}
          />
        </PreferencesGroup>
      )}

      {isVxlanBridge && (
        <PreferencesGroup title="VXLAN Bridge">
          <EntryRow title="Local VTEP Address" value={iface.vxlan?.local ?? ''} onChange={(e) => setVxlan({ local: e.target.value || undefined })} className="font-mono" error={checkIP(iface.vxlan?.local ?? '')} />
          <EntryRow title="Underlay Interface" value={iface.vxlan?.vtep ?? ''} onChange={(e) => setVxlan({ vtep: e.target.value || undefined })} className="font-mono" />
          <IntegerEntryRow title="UDP Port" optional min={1} max={65535} value={iface.vxlan?.port || null} onValueChange={(v) => setVxlan({ port: v || undefined })} placeholder="4789" />
        </PreferencesGroup>
      )}

      {isVnet && (
        <PreferencesGroup title="VNet">
          <IntegerEntryRow title="VNI" optional min={1} max={16777215} value={iface.vnet?.vni || null} onValueChange={(v) => set('vnet', { vlan: iface.vnet?.vlan ?? 0, vni: v ?? 0 })} />
          <IntegerEntryRow title="Transport VLAN" optional min={1} max={4094} value={iface.vnet?.vlan || null} onValueChange={(v) => set('vnet', { vni: iface.vnet?.vni ?? 0, vlan: v ?? 0 })} />
        </PreferencesGroup>
      )}

      {isBond && (
        <PreferencesGroup title="Bond">
          <ComboRow title="Members">
            <MemberPicker members={iface.bond?.members ?? []} nics={nics} extra={parentOptions} onChange={(v) => setBond({ members: v })} />
          </ComboRow>
          <ChoiceRow title="Mode" value={iface.bond?.mode || 'balance-rr'} choices={plain(BOND_MODES)} onChange={(v) => setBond({ mode: v })} />
          <IntegerEntryRow title="MII Monitor (ms, 0 = off)" optional min={0} value={iface.bond?.miimon || null} onValueChange={(v) => setBond({ miimon: v || undefined })} placeholder="100" />
          {(iface.bond?.mode === 'balance-xor' || iface.bond?.mode === '802.3ad') && (
            <ChoiceRow title="Transmit Hash Policy" value={iface.bond?.xmit_hash_policy || 'layer2'} choices={plain(BOND_HASH_POLICIES)} onChange={(v) => setBond({ xmit_hash_policy: v })} />
          )}
          {iface.bond?.mode === '802.3ad' && (
            <ChoiceRow title="LACP Rate" value={iface.bond?.lacp_rate || 'slow'} choices={plain(BOND_LACP_RATES)} onChange={(v) => setBond({ lacp_rate: v })} />
          )}
          {iface.bond?.mode === '802.3ad' && (
            <IntegerEntryRow title="Minimum Links" optional min={0} value={iface.bond?.min_links || null} onValueChange={(v) => setBond({ min_links: v || undefined })} placeholder="0" />
          )}
          <IntegerEntryRow title="Up Delay (ms)" optional min={0} value={iface.bond?.updelay || null} onValueChange={(v) => setBond({ updelay: v || undefined })} placeholder="0" />
          <IntegerEntryRow title="Down Delay (ms)" optional min={0} value={iface.bond?.downdelay || null} onValueChange={(v) => setBond({ downdelay: v || undefined })} placeholder="0" />
          {(iface.bond?.mode === 'active-backup' || iface.bond?.mode === 'balance-tlb' || iface.bond?.mode === 'balance-alb') && (
            <ChoiceRow
              title="Primary Member"
              value={iface.bond?.primary || ''}
              choices={[{ value: '', label: '- none -' }, ...(iface.bond?.members ?? []).map((m) => ({ value: m, label: selectorLabel(nics, m) }))]}
              onChange={(v) => setBond({ primary: v || undefined })}
            />
          )}
        </PreferencesGroup>
      )}

      {isVlan && (
        <PreferencesGroup title="VLAN">
          <IntegerEntryRow
            title="VLAN ID"
            min={1}
            max={4094}
            value={iface.vlan?.id ?? 0}
            onValueChange={(v) => onChange({ ...iface, vlan: { id: v } })}
            placeholder="100"
          />
        </PreferencesGroup>
      )}

      {!isVxlanBridge && (
        <PreferencesGroup>
          <ComboRow title="Addresses">
            <TagInput label="Addresses" values={iface.addresses ?? []} onChange={(v) => set('addresses', v)} placeholder="192.168.1.1/24, dhcp, slaac" mono validate={checkInterfaceAddress} />
          </ComboRow>
          <ComboRow title="Proxy Neighbors" subtitle="Answer ARP and NDP on this interface for these addresses (proxy_ndp is turned on for IPv6)">
            <TagInput label="Proxy Neighbors" values={iface.proxy_neighbors ?? []} onChange={(v) => set('proxy_neighbors', v)} placeholder="10.250.1.2, 2001:db8::2" mono validate={checkIP} />
          </ComboRow>
          {!isTunnel && (
            <ComboRow title="DHCP Options">
              <TagInput label="DHCP Options" values={iface.dhcp_options ?? []} onChange={(v) => set('dhcp_options', v)} placeholder="option:dns-server,8.8.8.8" />
            </ComboRow>
          )}
        </PreferencesGroup>
      )}

      {!isDummy && !isTunnel && !isBond && !isVlan && !isVxlan && !isVxlanBridge && (
        <PreferencesGroup title="Bridge">
          <SwitchRow title="Bridge" checked={hasBridge} onCheckedChange={toggleBridge} />
          {hasBridge && (
            <ComboRow title="Members">
              <MemberPicker members={iface.bridge!.members} nics={nics} extra={parentOptions} onChange={(v) => set('bridge', { ...iface.bridge!, members: v })} />
            </ComboRow>
          )}
          {hasBridge && (
            <SwitchRow title="Enable STP (Spanning Tree Protocol)" checked={iface.bridge!.stp} onCheckedChange={(v) => set('bridge', { ...iface.bridge!, stp: v })} />
          )}
        </PreferencesGroup>
      )}
    </div>
  )
}
