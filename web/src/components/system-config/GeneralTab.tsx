import { DraftControls } from '@/components/DraftControls'
import { DNSTab } from '@/components/system-config/DNSTab'
import { SSHTab } from '@/components/system-config/SSHTab'
import { EMPTY_SAVE, HostnameTab, SystemTab, TabSaveState } from '@/components/system-config/shared'
import { ReactNode, useEffect, useRef, useState } from 'react'

type GeneralTabShape = { initialSection: SystemTab }
type GeneralSectionShape = { title: string; focused?: boolean; children: ReactNode }

function GeneralSection({ title, focused = false, children }: GeneralSectionShape) {
  const ref = useRef<HTMLElement>(null)

  useEffect(() => {
    if (focused) ref.current?.scrollIntoView({ block: 'start' })
  }, [focused])

  return (
    <section ref={ref} aria-label={title} className="scroll-mt-4 space-y-3">
      <h2 className="px-4 text-base font-semibold">{title}</h2>
      {children}
    </section>
  )
}

export function GeneralTab({ initialSection }: GeneralTabShape) {
  const [hostname, setHostname] = useState<TabSaveState>(EMPTY_SAVE)
  const [dns, setDNS] = useState<TabSaveState>(EMPTY_SAVE)
  const [ssh, setSSH] = useState<TabSaveState>(EMPTY_SAVE)

  return (
    <div className="max-w-3xl space-y-8">
      <DraftControls isDirty={hostname.isDirty} saving={hostname.saving} onClick={hostname.save} />
      <DraftControls isDirty={dns.isDirty} saving={dns.saving} onClick={dns.save} />
      <DraftControls isDirty={ssh.isDirty} saving={ssh.saving} onClick={ssh.save} />
      <GeneralSection title="Hostname">
        <HostnameTab onStateChange={setHostname} />
      </GeneralSection>
      <GeneralSection title="DNS" focused={initialSection === 'dns'}>
        <DNSTab onStateChange={setDNS} />
      </GeneralSection>
      <GeneralSection title="SSH" focused={initialSection === 'ssh'}>
        <SSHTab onStateChange={setSSH} />
      </GeneralSection>
    </div>
  )
}
