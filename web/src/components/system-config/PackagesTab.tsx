import type { ConfigPackageRepositories as PackageRepositories, ConfigPackagesConfig as PackagesConfig } from '@/api'
import { ExtraRepositories, isURL, normalizeRepository } from '@/components/system-config/ExtraRepositories'
import { OnStateChange } from '@/components/system-config/shared'
import { api, apiRequest } from '@/lib/client'
import { useDataRefresh } from '@/lib/dataVersion'
import { useFetch } from '@/lib/useFetch'
import { usePageSave } from '@/lib/usePageSave'
import { Button, CodeView, ComboRow, EmptyState, EntryRow, IntegerEntryRow, PreferencesGroup, Row, Segmented, Select, SelectContent, SelectItem, SelectTrigger, SelectValue, Spinner, SwitchRow } from 'cheval-ui'
import { CircleAlert, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'

type PackagesTabShape = { onStateChange: OnStateChange }

type Channel = 'nightly' | 'stable' | 'none'

type ChannelOption = { value: Channel; label: string }

type SystemVersion = { alpine_branch?: string }

const DEFAULT_MIRROR = 'https://dl-cdn.alpinelinux.org/alpine'
const DEFAULT_ROUTIER_REPO = 'https://routier.chevalrouting.org/repo'
const NO_VRF = '__none__'

const CHANNEL_OPTIONS: ChannelOption[] = [
  { value: 'nightly', label: 'Nightly' },
  { value: 'stable', label: 'Stable' },
  { value: 'none', label: 'None' },
]

function validateHTTP(value: string): string | null {
  if (!value) return null
  return isURL(value, ['http:', 'https:']) ? null : 'Enter an http or https URL'
}

function trimSlash(value: string): string {
  return value.replace(/\/+$/, '')
}

function repositoryLines(repos: PackageRepositories, branch: string): string[] {
  const mirror = trimSlash(repos.mirror || DEFAULT_MIRROR)
  const lines = (repos.alpine?.length ? repos.alpine : ['main', 'community']).map((component) => `${mirror}/${branch}/${component}`)
  if (repos.testing) lines.push(`@testing ${mirror}/edge/testing`)
  const channel = repos.routier?.channel || 'nightly'
  if (channel !== 'none') lines.push(`${trimSlash(repos.routier?.url || DEFAULT_ROUTIER_REPO)}/${branch}/${channel}`)
  return [...lines, ...(repos.extra ?? []).map(normalizeRepository)]
}

function cleanRepositories(repos: PackageRepositories): PackageRepositories {
  const routier = { url: repos.routier?.url?.trim() || undefined, channel: repos.routier?.channel || undefined }
  return {
    mirror: repos.mirror?.trim() || undefined,
    alpine: repos.alpine?.length ? repos.alpine : undefined,
    testing: repos.testing || undefined,
    routier: routier.url || routier.channel ? routier : undefined,
    extra: repos.extra?.length ? repos.extra : undefined,
  }
}

function buildConfig(draft: PackagesConfig): PackagesConfig | null {
  const keys = draft.keys && Object.keys(draft.keys).length > 0 ? draft.keys : undefined
  const config: PackagesConfig = {
    vrf: draft.vrf || undefined,
    proxy: draft.proxy?.trim() || undefined,
    timeout: draft.timeout || undefined,
    cache: draft.cache || undefined,
    repositories: draft.repositories ? cleanRepositories(draft.repositories) : undefined,
    keys,
  }
  return Object.values(config).some((value) => value !== undefined) ? config : null
}

function withoutKey(keys: Record<string, string> | undefined, name: string): Record<string, string> {
  const next = { ...keys }
  delete next[name]
  return next
}

export function PackagesTab({ onStateChange }: PackagesTabShape) {
  const { data, isLoading, error, reload } = useFetch<PackagesConfig | null>(() => api.apiConfigSectionGet({ section: 'packages' }) as Promise<PackagesConfig | null>)
  const { data: vrfData } = useFetch<Record<string, unknown> | null>(() => api.apiConfigSectionGet({ section: 'vrfs' }) as Promise<Record<string, unknown> | null>)
  const { data: version } = useFetch<SystemVersion>(() => apiRequest<SystemVersion>('/api/system/version'))
  const [draft, setDraft] = useState<PackagesConfig>({})
  const [initialized, setInitialized] = useState(false)
  const { isDirty, markDirty, save, saving } = usePageSave('packages')
  useDataRefresh(() => setInitialized(false))

  useEffect(() => {
    if (isLoading || initialized || error) return
    setDraft(data ?? {})
    setInitialized(true)
  }, [data, isLoading, initialized, error])

  const handleSave = useCallback(() => save(buildConfig(draft)), [save, draft])
  useEffect(() => { onStateChange({ isDirty, saving, save: handleSave }) }, [isDirty, saving, handleSave, onStateChange])

  const patch = (next: Partial<PackagesConfig>) => { setDraft((prev) => ({ ...prev, ...next })); markDirty() }
  const patchRepos = (next: Partial<PackageRepositories>) => { setDraft((prev) => ({ ...prev, repositories: { ...prev.repositories, ...next } })); markDirty() }
  const toggleRepos = (on: boolean) => patch({ repositories: on ? {} : undefined })
  const setChannel = (channel: Channel) => patchRepos({ routier: { ...draft.repositories?.routier, channel } })
  const setRoutierURL = (url: string) => patchRepos({ routier: { ...draft.repositories?.routier, url } })
  const setCommunity = (on: boolean) => patchRepos({ alpine: on ? undefined : ['main'] })
  const removeKey = (name: string) => patch({ keys: withoutKey(draft.keys, name) })

  if (isLoading) return <Spinner />
  if (error) return <EmptyState icon={<CircleAlert />} title="Packages Unavailable" message={error} action={<Button variant="outline" onClick={() => { void reload(true) }}>Retry</Button>} />

  const vrfNames = Object.keys(vrfData ?? {}).sort()
  const repos = draft.repositories
  const channel = (repos?.routier?.channel || 'nightly') as Channel
  const community = !repos?.alpine?.length || repos.alpine.includes('community')
  const branch = version?.alpine_branch || 'vX.Y'
  const keyNames = Object.keys(draft.keys ?? {}).sort()

  return (
    <div className="space-y-6">
      <PreferencesGroup title="Network">
        <ComboRow title="VRF" subtitle="dns.nameservers must include a server reachable in this VRF">
          <Select value={draft.vrf || NO_VRF} onValueChange={(v) => patch({ vrf: v === NO_VRF ? undefined : v })}>
            <SelectTrigger className="font-mono"><SelectValue /></SelectTrigger>
            <SelectContent>
              <SelectItem value={NO_VRF}>None (default VRF)</SelectItem>
              {vrfNames.map((v) => <SelectItem key={v} value={v} className="font-mono">{v}</SelectItem>)}
            </SelectContent>
          </Select>
        </ComboRow>
        <EntryRow title="Proxy" value={draft.proxy ?? ''} onChange={(e) => patch({ proxy: e.target.value })} placeholder="Optional" error={validateHTTP(draft.proxy?.trim() ?? '')} autoComplete="off" className="font-mono" />
        <IntegerEntryRow title="Timeout" optional min={1} value={draft.timeout ?? null} onValueChange={(v) => patch({ timeout: v ?? undefined })} placeholder="apk default (60)" suffix="s" className="font-mono" />
        <SwitchRow title="Package Cache" subtitle="Keeps downloaded packages in /var/cache/apk" checked={!!draft.cache} onCheckedChange={(v) => patch({ cache: v || undefined })} />
      </PreferencesGroup>

      <PreferencesGroup title="Repositories">
        <SwitchRow title="Manage Repositories" subtitle="Replaces /etc/apk/repositories on apply" checked={!!repos} onCheckedChange={toggleRepos} />
        {repos && (
          <>
            <EntryRow title="Alpine Mirror" value={repos.mirror ?? ''} onChange={(e) => patchRepos({ mirror: e.target.value })} placeholder={DEFAULT_MIRROR} error={validateHTTP(repos.mirror?.trim() ?? '')} className="font-mono" />
            <SwitchRow title="Community" checked={community} onCheckedChange={setCommunity} />
            <SwitchRow title="Testing" subtitle="From edge, installed only as name@testing" checked={!!repos.testing} onCheckedChange={(v) => patchRepos({ testing: v || undefined })} />
            <ComboRow title="Routier Channel">
              <Segmented label="Routier Channel" value={channel} onChange={setChannel} options={CHANNEL_OPTIONS} />
            </ComboRow>
            {channel !== 'none' && (
              <EntryRow title="Routier Repository" value={repos.routier?.url ?? ''} onChange={(e) => setRoutierURL(e.target.value)} placeholder={DEFAULT_ROUTIER_REPO} error={validateHTTP(repos.routier?.url?.trim() ?? '')} className="font-mono" />
            )}
          </>
        )}
      </PreferencesGroup>

      {repos && (
        <ExtraRepositories values={repos.extra ?? []} onChange={(v) => patchRepos({ extra: v })} />
      )}

      {repos && (
        <PreferencesGroup title="Rendered Repositories">
          <CodeView code={repositoryLines(repos, branch).join('\n')} label="/etc/apk/repositories" className="max-w-full" />
        </PreferencesGroup>
      )}

      {keyNames.length > 0 && (
        <PreferencesGroup title="Trusted Keys" description="Written to /etc/apk/keys; add keys in the configuration file">
          {keyNames.map((name) => (
            <Row key={name} title={<span className="font-mono">{name}.rsa.pub</span>}>
              <Button variant="ghost" size="icon" onClick={() => removeKey(name)} aria-label={`Remove ${name}`} title="Remove Key" className="text-muted-foreground hover:text-destructive">
                <Trash2 className="h-4 w-4" />
              </Button>
            </Row>
          ))}
        </PreferencesGroup>
      )}
    </div>
  )
}
