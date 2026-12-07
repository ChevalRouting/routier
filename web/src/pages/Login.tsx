import { selfApi } from '@/lib/client'
import { signInFromHub } from '@/lib/hubSession'
import { SELF, switchInstance } from '@/lib/instance'
import { setToken } from '@/lib/utils'
import { Label, LoginForm, Spinner, Switch } from 'cheval-ui'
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
    <LoginForm onSubmit={handleSubmit}>
      {hub && (
        <div className="flex items-center justify-between gap-3">
          <div className="min-w-0 space-y-0.5">
            <Label htmlFor="hub-remember">Remember in Winterboard</Label>
            <p id="hub-remember-description" className="text-xs text-muted-foreground">Sign in automatically next time</p>
          </div>
          <Switch id="hub-remember" aria-describedby="hub-remember-description" checked={remember} onCheckedChange={setRemember} />
        </div>
      )}
    </LoginForm>
  )
}
