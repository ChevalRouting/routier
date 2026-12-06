import { hubCredential, hubRuntime, hubStorageKey } from 'winterboard-client'
import { selfApi } from './client'
import { SELF, switchInstance } from './instance'
import { setToken } from './utils'

const ATTEMPT_KEY = hubStorageKey('routier_hub_sign_in')
const RETRY_AFTER_MS = 30_000

let attempted = false
let pending: Promise<boolean> | null = null

function recentlyAttempted(): boolean {
  try {
    return Date.now() - Number(sessionStorage.getItem(ATTEMPT_KEY) || 0) < RETRY_AFTER_MS
  } catch {
    return false
  }
}

function recordAttempt() {
  try {
    sessionStorage.setItem(ATTEMPT_KEY, String(Date.now()))
  } catch {
    return
  }
}

async function attemptSignIn(): Promise<boolean> {
  const credential = await hubCredential().catch(() => null)
  if (!credential?.username || !credential.password) return false
  recordAttempt()
  try {
    const { token } = await selfApi.apiAuthLoginPost({ TypesLoginRequest: { username: credential.username, password: credential.password } })
    setToken(token)
    switchInstance(SELF)
    return true
  } catch {
    return false
  }
}

function settle() {
  pending = null
}

export function skipHubSignIn() {
  attempted = true
}

export function signInFromHub(): Promise<boolean> {
  if (pending) return pending
  if (!hubRuntime() || attempted || recentlyAttempted()) return Promise.resolve(false)
  attempted = true
  pending = attemptSignIn().finally(settle)
  return pending
}
