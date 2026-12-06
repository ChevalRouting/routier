import { CodeView } from 'cheval-ui'

interface CodeBlockProps {
  children?: string
  className?: string
  lineNumbers?: boolean
  emptyLabel?: string
}

export function CodeBlock({ children = '', className, lineNumbers, emptyLabel }: CodeBlockProps) {
  return <CodeView code={children} wrap lineNumbers={lineNumbers} emptyLabel={emptyLabel} className={className} />
}
