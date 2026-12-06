import type { MenuItem, ThemePreference } from 'cheval-ui'
import { Monitor, Moon, Sun } from 'lucide-react'

interface AppearanceOption {
  value: ThemePreference
  label: string
  icon: MenuItem['icon']
}

export const APPEARANCE_OPTIONS: AppearanceOption[] = [
  { value: 'system', label: 'Follow System', icon: Monitor },
  { value: 'light', label: 'Light', icon: Sun },
  { value: 'dark', label: 'Dark', icon: Moon },
]
