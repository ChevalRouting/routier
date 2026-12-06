import { apiRequest } from '@/lib/client'
import { AlertDialog, Badge, Button, PreferencesGroup, Row, Table, TableBody, TableCell, TableGroup, TableHead, TableHeader, TableRow } from 'cheval-ui'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'
import { UpgradeModal } from './UpgradeModal'

interface SystemVersion {
  version: string
  kernel: string
  flavor: string
  reboot_pending: boolean
  live: boolean
}

interface UpdatePackage {
  name: string
  old: string
  new: string
}

interface SystemUpdates {
  version: string
  packages: UpdatePackage[]
  reboot_required: boolean
  self_update: boolean
  live: boolean
  checked_at: string
}

type UpdatesPanelShape = { onActionChange: (a: React.ReactNode) => void }

export default function UpdatesPanel({ onActionChange }: UpdatesPanelShape) {
  const [version, setVersion] = useState<SystemVersion | null>(null)
  const [updates, setUpdates] = useState<SystemUpdates | null>(null)
  const [checking, setChecking] = useState(false)
  const [upgradeOpen, setUpgradeOpen] = useState(false)
  const [rebooting, setRebooting] = useState(false)
  const [confirmReboot, setConfirmReboot] = useState(false)

  const loadVersion = () =>
    apiRequest<SystemVersion>('/api/system/version').then(setVersion).catch(() => {})

  useEffect(() => { loadVersion() }, [])

  const check = useCallback(async () => {
    setChecking(true)
    try {
      const result = await apiRequest<SystemUpdates>('/api/system/updates?refresh=1')
      result.packages = result.packages ?? []
      setUpdates(result)
      if (result.packages.length === 0) toast.success('System is up to date')
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setChecking(false)
    }
  }, [])

  const reboot = async () => {
    setRebooting(true)
    try {
      await apiRequest('/api/system/reboot', { method: 'POST' })
      toast.message('Rebooting, the appliance will be unreachable for a moment')
    } catch (e) {
      toast.error((e as Error).message)
      setRebooting(false)
    }
  }

  const live = version?.live ?? false
  const pkgs = updates?.packages ?? []
  const pkgCount = pkgs.length

  useEffect(() => {
    onActionChange(
      <div className="flex items-center gap-2">
        <Button variant="outline" onClick={check} disabled={live} busy={checking}>Check for Updates</Button>
        <Button variant="suggested" onClick={() => setUpgradeOpen(true)} disabled={live || pkgCount === 0}>Update…</Button>
      </div>
    )
    return () => onActionChange(null)
  }, [checking, live, pkgCount, check, onActionChange])

  return (
    <div className="space-y-6">
      <PreferencesGroup>
        <Row title="Current Version" subtitle={version ? `kernel ${version.kernel}` : undefined}>
          <span className="font-mono text-sm">{version?.version || '…'}</span>
        </Row>

        {version?.reboot_pending && (
          <Row title="Reboot Pending" subtitle="A new kernel is installed but not running">
            <Button size="sm" variant="destructive" onClick={() => setConfirmReboot(true)} busy={rebooting}>Reboot Now…</Button>
          </Row>
        )}

        {live && <Row title="Live Image" subtitle="Running from the live image. Updates require a disk install (run setup-routier)." />}

        {updates && !live && (
          <Row
            title={pkgs.length === 0 ? 'System is up to date' : `${pkgs.length} update${pkgs.length === 1 ? '' : 's'} available`}
          >
            {updates.reboot_required && <Badge variant="warning">kernel, reboot needed</Badge>}
            {updates.self_update && <Badge variant="neutral">web UI will restart</Badge>}
          </Row>
        )}
      </PreferencesGroup>

      {updates && !live && pkgs.length > 0 && (
        <TableGroup title="Packages">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Package</TableHead>
                <TableHead>Installed</TableHead>
                <TableHead>Available</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {pkgs.map((p) => (
                <TableRow key={p.name}>
                  <TableCell data-title className="font-mono text-xs">{p.name}</TableCell>
                  <TableCell className="font-mono text-xs text-muted-foreground">{p.old}</TableCell>
                  <TableCell className="font-mono text-xs">{p.new}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableGroup>
      )}

      <UpgradeModal
        open={upgradeOpen}
        selfUpdate={updates?.self_update ?? false}
        onClose={() => { setUpgradeOpen(false); loadVersion() }}
      />

      <AlertDialog
        open={confirmReboot}
        onCancel={() => setConfirmReboot(false)}
        onConfirm={() => { setConfirmReboot(false); void reboot() }}
        title="Reboot Router?"
        description="Connectivity drops until the router is back up"
        confirmLabel="Reboot"
        destructive
      />
    </div>
  )
}
