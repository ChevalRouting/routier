import { StrictMode, type ReactNode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter, useNavigate } from 'react-router-dom'
import { ThemeProvider, Toaster, useTheme } from 'cheval-ui'
import { HubSlot, WinterboardProvider, hubBase, useHubTheme } from 'winterboard-client'
import App from './App.tsx'
import 'cheval-ui/styles.css'
import './index.css'

type HubProps = { children: ReactNode }

function RoutierToaster() {
  const { theme } = useTheme()
  return <Toaster theme={theme} />
}

function HubTheme() {
  const { setPreference } = useTheme()
  useHubTheme(setPreference)
  return null
}

function Hub({ children }: HubProps) {
  const navigate = useNavigate()
  return <WinterboardProvider onNavigate={navigate}>{children}</WinterboardProvider>
}

function Root() {
  return (
    <ThemeProvider storageKey="routier-theme" variant="macos">
      <Hub>
        <HubTheme />
        <App />
        <HubSlot name="phone.home" />
        <RoutierToaster />
      </Hub>
    </ThemeProvider>
  )
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <BrowserRouter basename={hubBase()}>
      <Root />
    </BrowserRouter>
  </StrictMode>,
)
