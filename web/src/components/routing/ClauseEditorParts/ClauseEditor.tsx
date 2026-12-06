import { ClauseOp, ClauseValueInput, CUSTOM_OP } from '@/components/routing/ClauseEditor'
import { RowMenu } from '@/components/routing/RowMenu'
import { KVPair, newId } from '@/components/routing/shared'
import { Button, Input, Select, SelectContent, SelectGroup, SelectItem, SelectLabel, SelectTrigger, SelectValue } from 'cheval-ui'
import { Plus } from 'lucide-react'
import { useState } from 'react'

type ClauseEditorShape = {
  pairs: KVPair[]
  onChange: (v: KVPair[]) => void
  catalog: ClauseOp[]
  prefixListNames: string[]
  verb: 'match' | 'set'
}

export function ClauseEditor({
  pairs, onChange, catalog, prefixListNames, verb,
}: ClauseEditorShape) {
  const [customIds, setCustomIds] = useState<Set<number>>(new Set())
  const groups = [...new Set(catalog.map((o) => o.group))]

  const upd = (id: number, patch: Partial<KVPair>) =>
    onChange(pairs.map((p) => (p._id === id ? { ...p, ...patch } : p)))
  const add = () => onChange([...pairs, { _id: newId(), key: '', value: '' }])
  const remove = (id: number) => onChange(pairs.filter((p) => p._id !== id))

  const pickOp = (id: number, opKey: string) => {
    if (opKey === CUSTOM_OP) {
      setCustomIds((s) => new Set(s).add(id))
      upd(id, { key: '' })
      return
    }
    setCustomIds((s) => { const n = new Set(s); n.delete(id); return n })
    upd(id, { key: opKey, value: '' })
  }

  return (
    <div className="space-y-1.5">
      {pairs.map(({ _id, key, value }) => {
        const op = catalog.find((o) => o.key === key)
        const isCustom = customIds.has(_id) || (!op && key !== '')
        const selectValue = isCustom ? CUSTOM_OP : (op ? op.key : undefined)
        return (
          <div key={_id} className="flex items-start gap-1.5">
            <Select value={selectValue} onValueChange={(v) => pickOp(_id, v)}>
              <SelectTrigger className="w-40 shrink-0"><SelectValue placeholder={`${verb}…`} /></SelectTrigger>
              <SelectContent>
                {groups.map((g) => (
                  <SelectGroup key={g}>
                    <SelectLabel>{g}</SelectLabel>
                    {catalog.filter((o) => o.group === g).map((o) => (
                      <SelectItem key={o.key} value={o.key}>{o.label}</SelectItem>
                    ))}
                  </SelectGroup>
                ))}
                <SelectGroup>
                  <SelectItem value={CUSTOM_OP}>Custom…</SelectItem>
                </SelectGroup>
              </SelectContent>
            </Select>

            <div className="flex-1 min-w-0 space-y-1.5">
              {isCustom ? (
                <>
                  <Input
                    value={key}
                    onChange={(e) => upd(_id, { key: e.target.value })}
                    placeholder={`raw ${verb} token`}
                    className="font-mono w-full"
                  />
                  <Input
                    value={value}
                    onChange={(e) => upd(_id, { value: e.target.value })}
                    placeholder="value"
                    className="font-mono w-full"
                  />
                </>
              ) : (
                <>
                  <ClauseValueInput op={op} value={value} onChange={(v) => upd(_id, { value: v })} prefixListNames={prefixListNames} />
                  {op && <p className="text-xs leading-tight text-muted-foreground px-0.5">{op.desc}</p>}
                </>
              )}
            </div>

            <RowMenu label="Clause Actions" removeLabel="Remove Clause" onRemove={() => remove(_id)} />
          </div>
        )
      })}
      <Button variant="ghost" size="sm" onClick={add}>
        <Plus className="h-4 w-4" aria-hidden="true" />{verb === 'match' ? 'Add Match' : 'Add Set'}
      </Button>
    </div>
  )
}
