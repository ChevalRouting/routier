import { advancedMenus } from '@/lib/navigation'
import { PageHeader, PreferencesGroup, Row } from 'cheval-ui'
import { SlidersHorizontal } from 'lucide-react'
import { Navigate, useNavigate, useParams } from 'react-router-dom'

export default function MobileMenu() {
  const { group = '' } = useParams()
  const navigate = useNavigate()
  const menus = advancedMenus
  const menu = menus.find((entry) => entry.key === group)

  if (!menu) return <Navigate to="/" replace />

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <PageHeader title={menu.label} />

      {(menu.sections ?? []).map((section) => (
        <PreferencesGroup key={section.title ?? ''} title={section.title}>
          {section.items.map((item) => (
            <Row key={item.to} title={item.label} prefix={<item.icon className="h-5 w-5" />} onClick={() => navigate(item.to)} />
          ))}
        </PreferencesGroup>
      ))}

      {menu.items.length > 0 && (
        <PreferencesGroup>
          {menu.items.map((item) => (
            <Row key={item.to} title={item.label} prefix={<item.icon className="h-5 w-5" />} onClick={() => navigate(item.to)} />
          ))}
        </PreferencesGroup>
      )}

      {menu.key === 'more' && (
        <PreferencesGroup>
          <Row title="Preferences" prefix={<SlidersHorizontal className="h-5 w-5" />} onClick={() => navigate('/settings')} />
        </PreferencesGroup>
      )}
    </div>
  )
}
