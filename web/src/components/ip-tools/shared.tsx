import { CopyButton, EntryRow, NoticeBanner, Table, TableBody, TableCell, TableRow } from 'cheval-ui'
import { useEffect, useState } from 'react'

type BinaryRowShape = { bits: string; prefix: number; is4: boolean }

type ResultTableShape = { rows: CalcRow[]; prefix: number; is4: boolean }

type ToolInputShape = {
  label: string
  hint?: string
  value: string
  placeholder?: string
  onChange: (event: React.ChangeEvent<HTMLInputElement>) => void
}

type ErrorNoteShape = { message: string }

type TABSShape = { key: Tab; label: string }

export type Tab = 'subnet' | 'reverse' | 'range'

export function useDebounced<T>(value: T, delay = 250): T {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const id = setTimeout(() => setDebounced(value), delay)
    return () => clearTimeout(id)
  }, [value, delay])
  return debounced
}

export function errorMessage(err: unknown): string {
  return err instanceof Error ? err.message : 'invalid input'
}

export function formatBits(raw: string, prefix: number, is4: boolean): [string, string | null] {
  const group = is4 ? 8 : 16
  let out = ''
  let splitAt = -1
  for (let i = 0; i < raw.length; i++) {
    if (i > 0 && i % group === 0) out += '.'
    if (i === prefix) {
      splitAt = out.length
      out += ' '
    }
    out += raw[i]
  }
  if (splitAt < 0) return [out, null]
  return [out.slice(0, splitAt), out.slice(splitAt + 1)]
}

export function BinaryRow({ bits, prefix, is4 }: BinaryRowShape) {
  const [net, host] = formatBits(bits, prefix, is4)
  return (
    <span className="font-mono text-xs whitespace-pre">
      <span className="text-primary">{net}</span>
      {host !== null && <span className="text-muted-foreground">{' ' + host}</span>}
    </span>
  )
}

export interface CalcRow {
  label: string
  value: string
  bits?: string
}

export function ResultTable({ rows, prefix, is4 }: ResultTableShape) {
  return (
    <Table inset cards={false}>
      <TableBody>
        {rows.map((row) => (
          <TableRow key={row.label}>
            <TableCell className="w-28 whitespace-nowrap align-top font-medium text-muted-foreground">{row.label}</TableCell>
            <TableCell className="whitespace-nowrap align-top font-mono">
              <span className="inline-flex items-center gap-1.5">
                {row.value}
                <CopyButton text={row.value} />
              </span>
            </TableCell>
            <TableCell className="hidden align-top sm:table-cell">
              {row.bits && <BinaryRow bits={row.bits} prefix={prefix} is4={is4} />}
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  )
}

export function ToolInput({ label, hint, value, onChange, placeholder }: ToolInputShape) {
  return <EntryRow title={label} help={hint} value={value} onChange={onChange} placeholder={placeholder} className="font-mono" spellCheck={false} autoComplete="off" />
}

export function ErrorNote({ message }: ErrorNoteShape) {
  return <NoticeBanner intent="danger">{message}</NoticeBanner>
}

export const TABS: TABSShape[] = [
  { key: 'subnet', label: 'Subnet Calculator' },
  { key: 'reverse', label: 'Reverse DNS' },
  { key: 'range', label: 'Range to CIDR' },
]
