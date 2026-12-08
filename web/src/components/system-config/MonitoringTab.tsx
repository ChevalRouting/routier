import type { ConfigConfig as Config, ConfigFlowsConfig as FlowsConfig, ConfigLLDPConfig as LLDPConfig, ConfigMonitoringConfig as MonitoringConfig, ConfigReportsConfig as ReportsConfig } from '@/api'
import { FlowSettings } from '@/components/system-config/MonitoringParts/FlowSettings'
import { ReportSettings } from '@/components/system-config/MonitoringParts/ReportSettings'
import { INTERVAL_KEYS, OnStateChange } from '@/components/system-config/shared'
import { api } from '@/lib/client'
import { useDataRefresh } from '@/lib/dataVersion'
import { useFetch } from '@/lib/useFetch'
import { usePageSave } from '@/lib/usePageSave'
import { IntegerEntryRow, PreferencesGroup, Spinner, SwitchRow, TagInput } from 'cheval-ui'
import { useCallback, useEffect, useMemo, useState } from 'react'

type MonitoringTabShape = { onStateChange: OnStateChange }

function watchableInterfaces(cfg: Config | null): string[] {
  if (!cfg) return []
  const names = [...Object.keys(cfg.interfaces ?? {}), ...Object.keys(cfg.vpn?.wireguard ?? {}), ...Object.keys(cfg.vrfs ?? {})]
  return [...new Set(names)].sort()
}

export function MonitoringTab({ onStateChange }: MonitoringTabShape) {
  const { data, isLoading } = useFetch<MonitoringConfig>(() => api.apiConfigSectionGet({ section: 'monitoring' }) as Promise<MonitoringConfig>)
  const [monitoring, setMonitoring] = useState<MonitoringConfig>({})
  const [intervalRaw, setIntervalRaw] = useState<Record<string, string>>({})
  const [initialized, setInitialized] = useState(false)
  const { data: config } = useFetch<Config>(() => api.apiConfigGet() as Promise<Config>)
  const interfaces = useMemo(() => watchableInterfaces(config), [config])
  const { isDirty, markDirty, save, saving } = usePageSave('monitoring')
  useDataRefresh(() => setInitialized(false))

  useEffect(() => {
    if (data && !initialized) {
      setMonitoring(data)
      const raw: Record<string, string> = {}
      for (const { key } of INTERVAL_KEYS) raw[key] = String(data.collection?.[key] ?? 60)
      setIntervalRaw(raw)
      setInitialized(true)
    }
  }, [data, initialized])

  const handleSave = useCallback(() => save(monitoring), [save, monitoring])
  useEffect(() => { onStateChange({ isDirty, saving, save: handleSave }) }, [isDirty, saving, handleSave, onStateChange])

  const updateInterval = (key: string, raw: string) => {
    setIntervalRaw((p) => ({ ...p, [key]: raw }))
    const n = parseInt(raw, 10)
    if (!isNaN(n) && n >= 10) setMonitoring((prev) => ({ ...prev, collection: { ...prev.collection, [key]: n } }))
    markDirty()
  }

  const lldp = monitoring.lldp ?? {}
  const patchLldp = (next: Partial<LLDPConfig>) => { setMonitoring((prev) => ({ ...prev, lldp: { ...prev.lldp, ...next } })); markDirty() }
  const setFlows = (flows: FlowsConfig) => { setMonitoring((prev) => ({ ...prev, flows })); markDirty() }
  const setReports = (reports: ReportsConfig) => { setMonitoring((prev) => ({ ...prev, reports })); markDirty() }

  if (isLoading) return <Spinner />

  return (
    <div className="space-y-6">
      <PreferencesGroup title="Collection Intervals" description="Minimum 10 seconds">
        {INTERVAL_KEYS.map(({ key, label }) => (
          <IntegerEntryRow
            key={key}
            title={label}
            optional
            min={10}
            units={[{ label: 's', factor: 1 }, { label: 'min', factor: 60 }]}
            value={intervalRaw[key] ? Number(intervalRaw[key]) : null}
            onValueChange={(v) => updateInterval(key, v === null ? '' : String(v))}
            placeholder="60"
          />
        ))}
      </PreferencesGroup>

      <PreferencesGroup title="Link-Layer Discovery" description="Discovered devices appear in Monitoring › Network › Neighbors">
        <SwitchRow
          title="LLDP / CDP"
          subtitle="Run lldpd"
          checked={!!lldp.enabled}
          onCheckedChange={(v) => patchLldp({ enabled: v })}
        />
      </PreferencesGroup>

      {lldp.enabled && (
        <>
          <PreferencesGroup>
            <SwitchRow
              title="Receive CDP"
              subtitle="Also discover neighbors advertising Cisco Discovery Protocol"
              checked={!!lldp.cdp}
              onCheckedChange={(v) => patchLldp({ cdp: v })}
            />
            <SwitchRow
              title="Advertise This Router"
              subtitle="When off, lldpd only listens"
              checked={!!lldp.transmit}
              onCheckedChange={(v) => patchLldp({ transmit: v })}
            />
          </PreferencesGroup>

          <PreferencesGroup>
            <TagInput title="Interfaces" help="Empty uses every interface" label="Interfaces" values={lldp.interfaces ?? []} onChange={(v) => patchLldp({ interfaces: v })} placeholder="eth1" mono />
          </PreferencesGroup>
        </>
      )}

      <FlowSettings flows={monitoring.flows ?? {}} onChange={setFlows} />

      <ReportSettings reports={monitoring.reports ?? {}} interfaces={interfaces} flowsEnabled={!!monitoring.flows?.enabled} onChange={setReports} />
    </div>
  )
}
