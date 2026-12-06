import { RangeTool } from '@/components/ip-tools/RangeTool'
import { ReverseTool } from '@/components/ip-tools/ReverseTool'
import { Tab, TABS } from '@/components/ip-tools/shared'
import { SubnetTool } from '@/components/ip-tools/SubnetTool'
import { PageHeader, Tabs } from 'cheval-ui'
import { useState } from 'react'

export default function IpTools() {
  const [tab, setTab] = useState<Tab>('subnet')

  return (
    <div className="space-y-6">
      <PageHeader title="IP Tools" />
      <Tabs tabs={TABS} active={tab} onChange={setTab} />
      <div className="max-w-3xl">
        {tab === 'subnet' && <SubnetTool />}
        {tab === 'reverse' && <ReverseTool />}
        {tab === 'range' && <RangeTool />}
      </div>
    </div>
  )
}
