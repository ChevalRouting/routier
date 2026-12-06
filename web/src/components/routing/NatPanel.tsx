import type { NatKind, NatSpec, NatSettings } from '@/api'
import { NAT64Panel } from './NatPanelParts/NAT64Panel'
import { nat64DraftError, nat64Payload, nat64Rows, type NAT64Row } from './NatPanelParts/nat64'
import { api } from '@/lib/client'
import { useDataRefresh } from '@/lib/dataVersion'
import { useFetch } from '@/lib/useFetch'
import { Badge, EmptyState, MenuButton, Sheet, Spinner, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { ArrowLeftRight, Plus, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { toast } from 'sonner'
import { NatBody } from './NatPanelParts/NatBody'
import { RowMenu } from './RowMenu'
import { useSectionMenu } from './sectionAction'

type NatPanelShape = { onStateChange?: (s: NatSaveState) => void }

export const KIND_LABEL: Record<NatKind, string> = {
  masquerade: 'Masquerade',
  snat: 'SNAT',
  dnat: 'Port Forward (DNAT)',
}

export interface NatSaveState {
  isDirty: boolean
  saving: boolean
  save: () => void
  cancel: () => void
}

const KINDS: NatKind[] = ['masquerade', 'snat', 'dnat']

const KIND_ITEMS = KINDS.map((kind) => ({ key: kind, label: KIND_LABEL[kind] }))

export function natDetail(spec: NatSpec): string {
  return spec.kind === 'dnat'
    ? `${spec.in || 'any'} ${spec.proto || 'tcp'}/${spec.dport || '?'} → ${spec.to || '?'}`
    : spec.kind === 'snat'
      ? `${spec.source || 'any'} → ${spec.to || '?'}${spec.out ? ` out ${spec.out}` : ''}`
      : `out ${spec.out || 'any'}${spec.source ? ` from ${spec.source}` : ''}`
}

export default function NatPanel({ onStateChange }: NatPanelShape) {
  const { data, isLoading, reload } = useFetch<NatSettings>(() => api.apiNatConfigGet())
  const { data: vars } = useFetch(() => api.apiConfigNftablesVarsGet())
  const [specs, setSpecs] = useState<NatSpec[]>([])
  const [nat64, setNat64] = useState<NAT64Row[]>([])
  const [initialized, setInitialized] = useState(false)
  const [dirty, setDirty] = useState(false)
  const [saving, setSaving] = useState(false)
  const [openIndex, setOpenIndex] = useState<number | null>(null)
  const revision = useRef(0)

  useDataRefresh(() => { revision.current += 1; setInitialized(false); setDirty(false) })

  useEffect(() => {
    if (!isLoading && !initialized) {
      setSpecs(data?.rules ?? [])
      setNat64(nat64Rows(data?.nat64 ?? {}))
      setInitialized(true)
    }
  }, [isLoading, initialized, data])

  const ifaceVars = useMemo(
    () => (vars ?? []).map((v) => v.name).filter((n) => n.endsWith('_interfaces') || n === 'interfaces' || n === 'wireguard' || n === 'tunnels'),
    [vars],
  )
  const addrVars = useMemo(
    () => (vars ?? []).map((v) => v.name).filter((n) => n.includes('_address') || n.includes('_network')),
    [vars],
  )

  const update = (next: NatSpec[]) => { revision.current += 1; setSpecs(next); setDirty(true) }
  const updateNAT64 = (next: NAT64Row[]) => { revision.current += 1; setNat64(next); setDirty(true) }
  const setSpec = (i: number, patch: Partial<NatSpec>) =>
    update(specs.map((s, j) => (j === i ? { ...s, ...patch } : s)))
  const add = (kind: NatKind) => {
    update([...specs, kind === 'dnat' ? { kind, proto: 'tcp' } : { kind }])
    setOpenIndex(specs.length)
  }
  const remove = (i: number) => {
    update(specs.filter((_, j) => j !== i))
    setOpenIndex(null)
  }

  const save = useCallback(async () => {
    const error = nat64DraftError(nat64)
    if (error) { toast.error(error); return }
    const savedRevision = revision.current
    setSaving(true)
    try {
      await api.apiNatConfigPut({ ApiNatConfigPutRequest: { rules: specs, nat64: nat64Payload(nat64) } })
      if (revision.current === savedRevision) setDirty(false)
      toast.success('NAT configuration staged; apply to activate')
    } catch (err: unknown) {
      toast.error((err as Error).message || 'Failed to save NAT configuration')
    } finally {
      setSaving(false)
    }
  }, [specs, nat64])

  const cancel = useCallback(() => { revision.current += 1; setInitialized(false); setDirty(false); reload(true) }, [reload])

  useEffect(() => {
    onStateChange?.({ isDirty: dirty, saving, save, cancel })
  }, [dirty, saving, save, cancel, onStateChange])

  useSectionMenu('Add Rule', KIND_ITEMS, (key) => add(key as NatKind))

  if (isLoading) return <Spinner />

  const openSpec = openIndex !== null ? specs[openIndex] : undefined

  return (
    <div className="space-y-6">
      {specs.length === 0 ? (
        <EmptyState
          icon={<ArrowLeftRight />}
          title="No NAT Rules"
          action={(
            <MenuButton label="Add Rule" sections={[KINDS.map((kind) => ({ key: kind, label: KIND_LABEL[kind], onSelect: () => add(kind) }))]} className="h-[var(--control-height)] px-2.5">
              <Plus className="h-4 w-4" aria-hidden="true" />Add Rule
            </MenuButton>
          )}
        />
      ) : (
        <TableGroup title="Rules">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Kind</TableHead>
                <TableHead>Rule</TableHead>
                <TableHead priority={3}>Comment</TableHead>
                <TableHead className="w-[1%]" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {specs.map((spec, index) => (
                <TableRow
                  key={index}
                  onClick={() => setOpenIndex(index)}
                  openLabel={`${KIND_LABEL[spec.kind]} ${natDetail(spec)}`}
                  rowMenu={[[{ key: 'remove', label: 'Remove Rule', icon: Trash2, destructive: true, onSelect: () => remove(index) }]]}
                >
                  <TableCell data-title><Badge variant="secondary">{KIND_LABEL[spec.kind]}</Badge></TableCell>
                  <TableCell className="font-mono">{natDetail(spec)}</TableCell>
                  <TableCell className="text-muted-foreground">{spec.comment}</TableCell>
                  <TableCell className="w-[1%] whitespace-nowrap text-right">
                    <RowMenu label={`Actions for ${KIND_LABEL[spec.kind]}`} removeLabel="Remove Rule" onRemove={() => remove(index)} />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableGroup>
      )}
      <Sheet open={openSpec !== undefined} onClose={() => setOpenIndex(null)} title={openSpec ? KIND_LABEL[openSpec.kind] : 'NAT Rule'} dirty={false}>
        {openSpec && openIndex !== null && (
          <NatBody spec={openSpec} ifaceVars={ifaceVars} addrVars={addrVars} onChange={(patch) => setSpec(openIndex, patch)} />
        )}
      </Sheet>
      <NAT64Panel available={data?.nat64_available ?? false} subnets={nat64} onChange={updateNAT64} />
    </div>
  )
}

export { NatBody } from './NatPanelParts/NatBody'
