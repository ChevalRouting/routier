import { createContext, useContext, useEffect, useRef } from 'react'

export interface SectionActionItem { key: string; label: string }

export interface SectionAction {
  label: string
  onClick: () => void
  items?: SectionActionItem[]
  onSelect?: (key: string) => void
}

export const SectionActionContext = createContext<(action: SectionAction | null) => void>(() => {})

export function useSectionAction(label: string | null, onClick: () => void) {
  const set = useContext(SectionActionContext)
  const latest = useRef(onClick)
  latest.current = onClick
  useEffect(() => {
    if (!label) return
    set({ label, onClick: () => latest.current() })
    return () => set(null)
  }, [label, set])
}

export function useSectionMenu(label: string | null, items: SectionActionItem[], onSelect: (key: string) => void) {
  const set = useContext(SectionActionContext)
  const latest = useRef(onSelect)
  latest.current = onSelect
  const signature = items.map((item) => `${item.key}:${item.label}`).join('|')
  const itemsRef = useRef(items)
  itemsRef.current = items
  useEffect(() => {
    if (!label) return
    set({ label, onClick: () => {}, items: itemsRef.current, onSelect: (key) => latest.current(key) })
    return () => set(null)
  }, [label, signature, set])
}
