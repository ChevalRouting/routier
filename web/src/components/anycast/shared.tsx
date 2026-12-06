import { plural } from '@/lib/utils'
import { EntityRow } from '@/components/ui/EntityRow'
import { Badge, KeyValueEditor, type KeyValueEntry, StatusChip } from 'cheval-ui'

export interface HTTPCheck {
  verb?: string
  url?: string
  expected_code?: number
  headers?: Record<string, string>
  body?: string
  timeout?: number
}

export interface DNSCheck {
  resolver?: string
  type?: string
  query?: string
  expected?: string
  timeout?: number
}

export interface Endpoint {
  ip: string
  interface?: string
  distance?: number
  http_check?: HTTPCheck
  dns_check?: DNSCheck
}

export interface AnycastService {
  name: string
  active?: boolean
  anycast_ips?: string[]
  endpoints?: Endpoint[]
}

export interface AnycastConfig {
  services?: AnycastService[]
}

export interface RoutingSection {
  anycast?: AnycastConfig
  [key: string]: unknown
}

export const HTTP_VERBS = ['GET', 'POST', 'PUT', 'HEAD', 'DELETE', 'PATCH']

export function emptyService(): AnycastService {
  return { name: '', active: true, anycast_ips: [], endpoints: [] }
}

export function emptyEndpoint(): Endpoint {
  return { ip: '', distance: 0 }
}

export type CheckMode = 'none' | 'http' | 'dns'

export interface HeadersEditorProps {
  headers: Record<string, string>
  onChange: (h: Record<string, string>) => void
}

export function HeadersEditor({ headers, onChange }: HeadersEditorProps) {
  const entries = Object.entries(headers).map(([key, value]) => ({ key, value }))
  const handleChange = (next: KeyValueEntry[]) => onChange(Object.fromEntries(next.map((entry) => [entry.key, entry.value])))

  return (
    <KeyValueEditor
      title="Headers"
      entries={entries}
      onChange={handleChange}
      keyLabel="Header Name"
      valueLabel="Header Value"
      keyPlaceholder="Header-Name"
      valuePlaceholder="value"
      addLabel="Add Header"
      emptyLabel="No custom headers"
    />
  )
}

export interface EndpointEditorProps {
  endpoint: Endpoint
  onChange: (e: Endpoint) => void
  onDelete: () => void
}

export interface ServiceFormProps {
  service: AnycastService
  onChange: (s: AnycastService) => void
}

export interface ServiceRowProps {
  service: AnycastService
  onEdit: () => void
  onDelete: () => void
}

export function ServiceRow({ service, onEdit, onDelete }: ServiceRowProps) {
  return (
    <EntityRow title={service.name} onOpen={onEdit} onRemove={onDelete} removeLabel="Remove Service">
      <StatusChip intent={service.active ? 'success' : 'neutral'} label={service.active ? 'Active' : 'Inactive'} />
      {(service.anycast_ips ?? []).map((ip) => <Badge key={ip} variant="outline" className="font-mono">{ip}</Badge>)}
      {(service.endpoints ?? []).length > 0 && <Badge variant="outline">{plural((service.endpoints ?? []).length, 'endpoint')}</Badge>}
    </EntityRow>
  )
}
