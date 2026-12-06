import { useEffect, useState } from 'react'
import { CodeView, Dialog, NoticeBanner, Spinner } from 'cheval-ui'
import { api } from '@/lib/client'

type PlanDialogShape = { name: string; onClose: () => void }

export function PlanDialog({ name, onClose }: PlanDialogShape) {
  const [steps, setSteps] = useState<string[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let active = true
    api.apiSwitchesNamePlanGet({ name })
      .then((plan) => { if (active) setSteps(plan.steps) })
      .catch((err: Error) => { if (active) setError(err.message) })
    return () => { active = false }
  }, [name])

  return (
    <Dialog open onClose={onClose} title={`Device Changes for ${name}`} description="What applying the saved draft would send to the switch" size="xl">
      {error && <NoticeBanner intent="danger">{error}</NoticeBanner>}
      {!steps && !error && <Spinner />}
      {steps && (
        <CodeView code={steps.join('\n')} wrap label="Device changes" emptyLabel="The switch already matches the draft." />
      )}
    </Dialog>
  )
}
