import { PREFERENCES, PrefixRow, RADVDInterface, RADVDPrefix, RADVDRoute, RouteRow } from '@/components/routing/RadvdTab'
import { VarPickerInput } from '@/components/VarPickerInput'
import { checkIP } from '@/lib/validate'
import { Button, ChoiceRow, ComboRow, IntegerEntryRow, PreferencesGroup, Row, SwitchRow, TableGroup, TagInput } from 'cheval-ui'
import { Plus } from 'lucide-react'

type InterfaceSheetShape = {
  name: string
  iface: RADVDInterface
  onChangeName: (n: string) => void
  onChange: (i: RADVDInterface) => void
  ifaceNames: string[]
}

const SECOND_UNITS = [{ label: 's', factor: 1 }, { label: 'min', factor: 60 }]

export function InterfaceSheet({
  name,
  iface,
  onChangeName,
  onChange,
  ifaceNames,
}: InterfaceSheetShape) {
  const set = <K extends keyof RADVDInterface>(k: K, v: RADVDInterface[K]) =>
    onChange({ ...iface, [k]: v })

  const prefixes = iface.prefixes ?? []
  const routes = iface.routes ?? []

  const dhcp6Managed =
    !!iface.adv_managed_flag &&
    !!iface.adv_other_config_flag &&
    prefixes.length > 0 &&
    prefixes.every((p) => p.adv_on_link && !p.adv_autonomous)

  const setStatefulDhcp6 = (on: boolean) => {
    if (on) {
      onChange({
        ...iface,
        adv_send_advert: true,
        adv_managed_flag: true,
        adv_other_config_flag: true,
        prefixes: prefixes.map((p) => ({ ...p, adv_on_link: true, adv_autonomous: false })),
      })
    } else {
      onChange({ ...iface, adv_managed_flag: undefined, adv_other_config_flag: undefined })
    }
  }

  const addPrefix = () =>
    set('prefixes', [...prefixes, { prefix: '', adv_on_link: true, adv_autonomous: !iface.adv_managed_flag }])
  const updatePrefix = (i: number, p: RADVDPrefix) =>
    set('prefixes', prefixes.map((x, j) => (j === i ? p : x)))
  const deletePrefix = (i: number) =>
    set('prefixes', prefixes.filter((_, j) => j !== i))

  const addRoute = () =>
    set('routes', [...routes, { prefix: '' }])
  const updateRoute = (i: number, r: RADVDRoute) =>
    set('routes', routes.map((x, j) => (j === i ? r : x)))
  const deleteRoute = (i: number) =>
    set('routes', routes.filter((_, j) => j !== i))

  return (
    <div className="space-y-5">
      <PreferencesGroup>
        <ComboRow title="Interface Name">
          <VarPickerInput
            value={name}
            onChange={onChangeName}
            vars={ifaceNames}
            placeholder="interface name"
            prefix=""
            label="Interfaces"
            mono
          />
        </ComboRow>
        <SwitchRow
          title="Send Router Advertisements"
          checked={!!iface.adv_send_advert}
          onCheckedChange={(v) => set('adv_send_advert', v || undefined)}
        />
      </PreferencesGroup>

      <PreferencesGroup title="Advertisement">
        <IntegerEntryRow optional title="Min Interval" value={iface.min_rtr_adv_interval ?? null} onValueChange={(v) => set('min_rtr_adv_interval', v ?? undefined)} placeholder="200" min={3} max={1350} units={SECOND_UNITS} />
        <IntegerEntryRow optional title="Max Interval" value={iface.max_rtr_adv_interval ?? null} onValueChange={(v) => set('max_rtr_adv_interval', v ?? undefined)} placeholder="600" min={4} max={1800} units={SECOND_UNITS} />
        <IntegerEntryRow optional title="Default Lifetime" value={iface.adv_default_lifetime ?? null} onValueChange={(v) => set('adv_default_lifetime', v ?? undefined)} placeholder="1800" min={0} max={9000} units={SECOND_UNITS} />
        <ChoiceRow
          title="Default Preference"
          value={iface.adv_default_preference ?? ''}
          choices={[{ value: '', label: 'Default' }, ...PREFERENCES.map((p) => ({ value: p, label: p }))]}
          onChange={(v) => set('adv_default_preference', v || undefined)}
        />
        <IntegerEntryRow optional title="Link MTU" value={iface.adv_link_mtu ?? null} onValueChange={(v) => set('adv_link_mtu', v ?? undefined)} placeholder="1500" min={0} max={65535} stepper={false} />
        <ComboRow title="RA Source Address" subtitle="A VRRP virtual link-local address lets the RA source fail over">
          <TagInput
            values={iface.adv_ra_src_address ?? []}
            onChange={(v) => set('adv_ra_src_address', v.length ? v : undefined)}
            placeholder="fe80::1"
            validate={checkIP}
            mono
          />
        </ComboRow>
        <SwitchRow
          title="Stateful DHCPv6"
          subtitle="Sets the Managed and Other flags and marks prefixes non-autonomous"
          checked={dhcp6Managed}
          onCheckedChange={setStatefulDhcp6}
        />
        <SwitchRow title="Managed (M flag)" checked={!!iface.adv_managed_flag} onCheckedChange={(v) => set('adv_managed_flag', v || undefined)} />
        <SwitchRow title="Other Config (O flag)" checked={!!iface.adv_other_config_flag} onCheckedChange={(v) => set('adv_other_config_flag', v || undefined)} />
      </PreferencesGroup>

      <TableGroup
        title="Prefixes"
        className="space-y-4"
        header={
          <Button type="button" variant="ghost" size="sm" onClick={addPrefix}>
            <Plus className="h-4 w-4" aria-hidden="true" />Add Prefix
          </Button>
        }
      >
        {prefixes.length === 0 && (
          <PreferencesGroup>
            <Row title={<span className="text-muted-foreground">No prefixes, clients receive no addresses</span>} />
          </PreferencesGroup>
        )}
        {prefixes.map((p, i) => (
          <PrefixRow key={i} prefix={p} onChange={(v) => updatePrefix(i, v)} onDelete={() => deletePrefix(i)} />
        ))}
      </TableGroup>

      <PreferencesGroup title="RDNSS">
        <ComboRow title="Servers">
          <TagInput
            values={iface.rdnss?.servers ?? []}
            onChange={(v) => set('rdnss', v.length ? { ...iface.rdnss, servers: v } : undefined)}
            placeholder="2001:db8::53"
            validate={checkIP}
            mono
          />
        </ComboRow>
        <IntegerEntryRow
          optional
          title="Lifetime"
          value={iface.rdnss?.lifetime ?? null}
          onValueChange={(v) => set('rdnss', iface.rdnss?.servers?.length ? { ...iface.rdnss, lifetime: v ?? undefined } : undefined)}
          placeholder="600"
          min={0}
          units={SECOND_UNITS}
        />
      </PreferencesGroup>

      <PreferencesGroup
        title="Advertised Routes"
        header={
          <Button type="button" variant="ghost" size="sm" onClick={addRoute}>
            <Plus className="h-4 w-4" aria-hidden="true" />Add Route
          </Button>
        }
      >
        {routes.length === 0 && (
          <Row title={<span className="text-muted-foreground">No extra routes</span>} />
        )}
        {routes.map((r, i) => (
          <div key={i} className="px-4 py-2">
            <RouteRow route={r} onChange={(v) => updateRoute(i, v)} onDelete={() => deleteRoute(i)} />
          </div>
        ))}
      </PreferencesGroup>
    </div>
  )
}
