import { Button, EntryRow, PreferencesGroup, Row } from 'cheval-ui'
import { Trash2 } from 'lucide-react'
import { useState } from 'react'

type ExtraRepositoriesShape = { values: string[]; onChange: (values: string[]) => void }

const TAG_PATTERN = /^@[A-Za-z0-9][A-Za-z0-9_-]*$/

export function isURL(value: string, protocols: string[]): boolean {
  try {
    const url = new URL(value)
    return protocols.includes(url.protocol) && (url.protocol === 'file:' || !!url.host)
  } catch {
    return false
  }
}

export function normalizeRepository(value: string): string {
  return value.trim().split(/\s+/).join(' ')
}

export function validateExtra(value: string): string | null {
  const fields = normalizeRepository(value).split(' ')
  const location = fields.length === 2 && TAG_PATTERN.test(fields[0]) ? fields[1] : fields.length === 1 ? fields[0] : ''
  if (location.startsWith('/') || isURL(location, ['http:', 'https:', 'file:'])) return null
  return 'Enter a URL or absolute path, optionally after an @tag'
}

export function ExtraRepositories({ values, onChange }: ExtraRepositoriesShape) {
  const [input, setInput] = useState('')
  const entry = normalizeRepository(input)
  const error = entry ? validateExtra(entry) : null
  const canAdd = !!entry && !error && !values.includes(entry)

  const add = () => {
    if (!canAdd) return
    onChange([...values, entry])
    setInput('')
  }

  const handleKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.key !== 'Enter') return
    e.preventDefault()
    add()
  }

  return (
    <PreferencesGroup title="Extra Repositories">
      {values.map((value) => (
        <Row key={value} title={<span className="break-all font-mono font-normal">{value}</span>}>
          <Button variant="ghost" size="icon" onClick={() => onChange(values.filter((v) => v !== value))} aria-label={`Remove ${value}`} title="Remove Repository" className="text-muted-foreground hover:text-destructive">
            <Trash2 className="h-4 w-4" />
          </Button>
        </Row>
      ))}
      <EntryRow
        title="Add Repository"
        value={input}
        onChange={(e) => setInput(e.target.value)}
        onKeyDown={handleKeyDown}
        placeholder="@local https://packages.example.com/alpine"
        error={error}
        className="font-mono"
        suffix={<Button variant="outline" size="sm" onClick={add} disabled={!canAdd}>Add</Button>}
      />
    </PreferencesGroup>
  )
}
