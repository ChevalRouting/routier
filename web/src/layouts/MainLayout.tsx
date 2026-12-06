import PageErrorBoundary from '@/components/PageErrorBoundary'
import { DraftActionsContext, type DraftAction } from '@/lib/draftActions'
import { Outlet, useNavigate, useLocation } from 'react-router-dom'
import { navGroups } from '@/lib/navigation'
import { useEffect, useState, useCallback } from 'react'
import { useDataVersion } from '@/lib/dataVersion'
import { toast } from 'sonner'
import { AppShell, Button, NoticeBanner, useTheme, type MobileTab, type ShellAccount } from 'cheval-ui'
import { addStagingListener, api, ApiError } from '@/lib/client'
import DiffModal from '@/components/DiffModal'
import ApplyFailureModal from '@/components/ApplyFailureModal'
import { applyFailureFromResult, applyFailureFromError, type ApplyFailure } from '@/lib/applyFailure'
import { WatchdogConfirmBar } from '@/components/WatchdogConfirmBar'
import Logo from '@/components/Logo'
import { AnnouncementBanner } from '@/components/AnnouncementBanner'
import { useActiveInstance, useInstanceMenu } from '@/components/InstanceSwitcher'
import { AboutDialog } from '@/components/shell/AboutDialog'
import { APPEARANCE_OPTIONS } from '@/components/shell/appearance'
import { DraftBanner } from '@/components/shell/DraftBanner'
import { SaveMacroDialog } from '@/components/shell/SaveMacroDialog'
import { SELF, switchInstance } from '@/lib/instance'
import { useScrollRecovery } from '@/lib/useScrollRecovery'
import { clearToken } from '@/lib/utils'
import { skipHubSignIn } from '@/lib/hubSession'
import { HubSlot, useHubMenu } from 'winterboard-client'
import { LayoutDashboard, Network, Settings2, Activity, SlidersHorizontal, Handshake, Info, LogOut, MoreHorizontal } from 'lucide-react'

const menuPath = (key: string) => `/menu/${key}`

function isRootPath(pathname: string): boolean {
  return pathname === '/' || pathname.startsWith('/menu/')
}


type SidebarTopShape = { collapsed: boolean }

function hubSidebarTop({ collapsed }: SidebarTopShape) {
  return <HubSlot name="sidebar.top" compact={collapsed} />
}

function editableTarget(target: EventTarget | null): boolean {
  return target instanceof HTMLElement && (target.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName))
}

export default function MainLayout() {
  const [draftActions, setDraftActions] = useState<Record<string, DraftAction>>({})
  const [editorRevision, setEditorRevision] = useState(0)
  const registerDraftAction = useCallback((id: string, action: DraftAction | null) => {
    setDraftActions((current) => {
      const next = { ...current }
      if (action) next[id] = action
      else delete next[id]
      return next
    })
  }, [])
  const edits = Object.values(draftActions).filter((action) => action.isDirty || action.saving)
  const editing = edits.length > 0
  const savingDraft = edits.some((action) => action.saving)
  const saveDisabled = edits.some((action) => action.disabled)
  const saveDraft = useCallback(async () => {
    for (const action of edits) await action.save()
  }, [edits])
  const discardDraft = () => {
    if (edits.some((action) => !action.discard)) setEditorRevision((revision) => revision + 1)
    else edits.forEach((action) => action.discard?.())
  }
  const navigate = useNavigate()
  const location = useLocation()
  const [staging, setStaging] = useState(false)
  const [showDiff, setShowDiff] = useState(false)
  const [applying, setApplying] = useState(false)
  const [applyFailure, setApplyFailure] = useState<ApplyFailure | null>(null)
  const [showApplyLogs, setShowApplyLogs] = useState(false)
  const [pendingPoll, setPendingPoll] = useState(0)
  const [confirmationPending, setConfirmationPending] = useState<boolean | null>(null)
  const [showSaveMacro, setShowSaveMacro] = useState(false)
  const [aboutOpen, setAboutOpen] = useState(false)
  const { preference, setPreference } = useTheme()
  const instanceMenu = useInstanceMenu()
  const hubMenu = useHubMenu('account')
  const [hostname, setHostname] = useState('Routier')
  const { bump } = useDataVersion()
  const activeInstance = useActiveInstance()
  const onFriend = activeInstance.id !== 'self'
  useEffect(() => { setApplyFailure(null); setShowApplyLogs(false); setConfirmationPending(null); setShowDiff(false) }, [activeInstance.id])

  const returnToSelf = () => {
    switchInstance(SELF)
    bump()
    navigate('/')
  }

  useScrollRecovery(location.pathname)

  useEffect(() => addStagingListener((state) => {
    setStaging(state.pending)
  }), [])

  useEffect(() => {
    if (location.pathname.startsWith('/simple')) navigate('/', { replace: true })
  }, [location.pathname, navigate])

  useEffect(() => {
    api.apiConfigSectionGet({ section: 'hostname' }).then((h) => {
      const name = typeof h === 'string' && h ? h : 'Routier'
      setHostname(name)
    }).catch(() => setHostname('Routier'))
  }, [activeInstance.id])

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if ((event.ctrlKey !== event.metaKey) && event.key.toLowerCase() === 's' && editing) {
        event.preventDefault()
        if (!savingDraft && !saveDisabled) void saveDraft()
      }
      if (event.altKey && event.key === 'ArrowLeft' && !editableTarget(event.target)) {
        event.preventDefault()
        navigate(-1)
      }
    }
    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [editing, savingDraft, saveDisabled, saveDraft, navigate])

  const handleDiscard = async () => {
    try {
      await api.apiConfigStagingDelete()
      setApplyFailure(null)
      setShowApplyLogs(false)
      setStaging(false)
      bump()
      toast.success('Draft discarded')
    } catch (err: unknown) {
      toast.error((err as Error).message || 'Failed to discard the draft')
    }
  }

  const handleApply = async () => {
    if (confirmationPending !== false || applying) return
    setApplying(true)
    try {
      const result = await api.apiConfigApplyPost()
      setShowDiff(false)
      const failure = applyFailureFromResult(result)
      if (failure) {
        setApplyFailure(failure)
        return
      }
      setApplyFailure(null)
      setShowApplyLogs(false)
      setStaging(false)
      bump()
      if (result.warning) {
        toast.warning(`Applied with warning: ${result.warning}`)
      }
      if (result.snapID) {
        setConfirmationPending(true)
        setPendingPoll((k) => k + 1)
      } else {
        toast.success('Configuration applied')
      }
    } catch (err: unknown) {
      setShowDiff(false)
      if (err instanceof ApiError && err.status === 409) {
        setConfirmationPending(true)
        setPendingPoll((k) => k + 1)
        return
      }
      setApplyFailure(applyFailureFromError(err))
    } finally {
      setApplying(false)
    }
  }

  const handleKept = () => {
    setApplyFailure(null)
    setShowApplyLogs(false)
    setShowDiff(false)
    setPendingPoll(0)
    bump()
  }

  const signOut = () => {
    skipHubSignIn()
    clearToken()
    navigate('/login')
  }

  const account: ShellAccount = {
    name: onFriend ? activeInstance.label : hostname,
    detail: onFriend ? 'Friend' : SELF.label,
    label: 'Main Menu',
    sections: [
      instanceMenu,
      {
        title: 'Appearance',
        items: APPEARANCE_OPTIONS.map((option) => ({
          key: `appearance-${option.value}`,
          label: option.label,
          icon: option.icon,
          checked: preference === option.value,
          onSelect: () => setPreference(option.value),
        })),
      },
      [
        { key: 'preferences', label: 'Preferences', icon: SlidersHorizontal, onSelect: () => navigate('/settings') },
        { key: 'about', label: 'About Routier', icon: Info, onSelect: () => setAboutOpen(true) },
      ],
      [{ key: 'sign-out', label: 'Sign Out', icon: LogOut, onSelect: signOut }],
      ...hubMenu,
    ],
  }

  const mobileTabs: MobileTab[] = [
    { key: 'dashboard', label: 'Home', icon: LayoutDashboard, to: '/', exact: true },
    { key: 'network', label: 'Network', icon: Network, to: menuPath('network'), items: navGroups[1].items },
    { key: 'system', label: 'System', icon: Settings2, to: menuPath('system'), items: navGroups[2].items },
    { key: 'monitor', label: 'Monitor', icon: Activity, to: menuPath('monitor'), items: navGroups[3].items },
    { key: 'more', label: 'More', icon: MoreHorizontal, to: menuPath('more'), items: [...navGroups[4].items, { to: '/settings', label: 'Preferences', icon: SlidersHorizontal }] },
  ]

  const banners = (
    <div className="shrink-0 space-y-2 px-4 empty:hidden lg:px-6 [&:not(:empty)]:pb-1 [&:not(:empty)]:md:pt-3">
      {onFriend && (
        <NoticeBanner
          intent="info"
          icon={<Handshake className="h-4 w-4" />}
          title={`Configuring ${activeInstance.label}`}
          actions={<Button onClick={returnToSelf}>Return to This Instance</Button>}
        />
      )}
      <HubSlot name="banners" />
      <AnnouncementBanner />
      <WatchdogConfirmBar
        key={activeInstance.id}
        pollKey={pendingPoll}
        onPendingChange={setConfirmationPending}
        onKept={handleKept}
        onRolledBack={() => { setPendingPoll(0); bump() }}
      />
      <DraftBanner
        editing={editing}
        savingDraft={savingDraft}
        saveDisabled={saveDisabled}
        staging={staging}
        applying={applying}
        applyBlocked={confirmationPending !== false}
        applyFailure={applyFailure}
        canSaveMacro
        onSaveDraft={saveDraft}
        onDiscardEdits={discardDraft}
        onDiscardDraft={handleDiscard}
        onApply={() => setShowDiff(true)}
        onSaveMacro={() => setShowSaveMacro(true)}
        onShowLogs={() => setShowApplyLogs(true)}
      />
    </div>
  )

  return (
    <DraftActionsContext.Provider value={registerDraftAction}>
      <AppShell
        nav={navGroups}
        title={hostname}
        logo={Logo}
        account={account}
        banners={banners}
        mobileTabs={mobileTabs}
        isRootPath={isRootPath}
        showThemeToggle={false}
        collapsedStorageKey="sidebar-collapsed"
        sidebarTop={hubSidebarTop}
      >
        <div key={`${activeInstance.id}:${editorRevision}`}>
          <PageErrorBoundary key={location.pathname}>
            <Outlet />
          </PageErrorBoundary>
        </div>
      </AppShell>

      {showApplyLogs && applyFailure && <ApplyFailureModal failure={applyFailure} onClose={() => setShowApplyLogs(false)} />}

      {showDiff && (
        <DiffModal
          applying={applying}
          applyBlocked={confirmationPending !== false}
          onApply={handleApply}
          onClose={() => setShowDiff(false)}
        />
      )}

      <SaveMacroDialog open={showSaveMacro} onClose={() => setShowSaveMacro(false)} />
      <AboutDialog open={aboutOpen} onClose={() => setAboutOpen(false)} />
    </DraftActionsContext.Provider>
  )
}
