import { selfApi } from '@/lib/client'
import { signInFromHub } from '@/lib/hubSession'
import { SELF, switchInstance } from '@/lib/instance'
import { setToken } from '@/lib/utils'
import { LoginForm, PreferencesGroup, Spinner, SwitchRow } from 'cheval-ui'
import { useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { hubSaveCredential, inHub } from 'winterboard-client'

export default function Login() {
  const navigate = useNavigate()
  const hub = inHub()
  const [remember, setRemember] = useState(true)
  const [checking, setChecking] = useState(hub)

  useEffect(() => {
    if (!hub) return
    let active = true
    async function recover() {
      const signedIn = await signInFromHub()
      if (!active) return
      if (signedIn) navigate('/', { replace: true })
      else setChecking(false)
    }
    void recover()
    return () => { active = false }
  }, [hub, navigate])

  const handleSubmit = async (username: string, password: string) => {
    try {
      const { token } = await selfApi.apiAuthLoginPost({ TypesLoginRequest: { username, password } })
      setToken(token)
      switchInstance(SELF)
      if (hub && remember) void hubSaveCredential({ username, password })
      navigate('/')
    } catch (err: unknown) {
      const msg = (err as Error).message
      throw Object.assign(
        new Error(msg === 'Unauthorized' ? 'Invalid username or password' : (msg || 'Sign in failed, check the username and password')),
        { cause: err },
      )
    }
  }

  if (checking) return <Spinner />

  return (
    <>
      <LoginForm onSubmit={handleSubmit} />
      {hub && (
        <PreferencesGroup className="mt-4">
          <SwitchRow title="Remember in Winterboard" subtitle="Sign in automatically next time" checked={remember} onCheckedChange={setRemember} />
        </PreferencesGroup>
      )}
    </>
  )
}
