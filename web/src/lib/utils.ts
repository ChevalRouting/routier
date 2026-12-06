import { type ClassValue, clsx } from 'clsx'
import { twMerge } from 'tailwind-merge'
import { hubStorageKey } from 'winterboard-client'

type AShape = { dst: string; family: string }

type BShape = { dst: string; family: string }

export function onActivate(action: () => void) {
  return (event: React.KeyboardEvent) => {
    if (event.key !== 'Enter' && event.key !== ' ') return
    event.preventDefault()
    action()
  }
}

export function plural(count: number, noun: string, many = `${noun}s`): string {
  return `${count} ${count === 1 ? noun : many}`
}

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

const TOKEN_KEY = hubStorageKey('routier_token')

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY)
}

export function setToken(token: string): void {
  localStorage.setItem(TOKEN_KEY, token)
}

export function clearToken(): void {
  localStorage.removeItem(TOKEN_KEY)
}

export function isAuthenticated(): boolean {
  return !!getToken()
}

function expandIPv6(addr: string): number[] {
  const zoneIdx = addr.indexOf('%')
  if (zoneIdx >= 0) addr = addr.slice(0, zoneIdx)
  if (addr === '::') return new Array(16).fill(0)

  const dbl = addr.indexOf('::')
  let left: string[], right: string[]
  if (dbl === -1) {
    left = addr.split(':')
    right = []
  } else {
    left = dbl > 0 ? addr.slice(0, dbl).split(':') : []
    right = dbl < addr.length - 2 ? addr.slice(dbl + 2).split(':') : []
  }

  const fill = 8 - left.length - right.length
  const groups = [
    ...left.map(h => parseInt(h || '0', 16)),
    ...new Array(fill).fill(0),
    ...right.map(h => parseInt(h || '0', 16)),
  ]

  const bytes: number[] = []
  for (const g of groups) bytes.push((g >> 8) & 0xff, g & 0xff)
  return bytes
}

function isIPv4(addr: string): boolean {
  const parts = addr.split('.')
  if (parts.length !== 4) return false
  return parts.every((p) => /^\d+$/.test(p) && Number(p) >= 0 && Number(p) <= 255)
}

export function reverseDnsName(ip: string): string | null {
  const v = ip.trim()
  if (!v) return null

  if (isIPv4(v)) {
    return v.split('.').reverse().join('.') + '.in-addr.arpa'
  }

  if (v.includes(':')) {
    if (!v.includes('::') && v.split(':').length !== 8) return null

    const bytes = expandIPv6(v)
    if (bytes.length !== 16 || bytes.some((b) => Number.isNaN(b))) return null

    const nibbles: string[] = []
    for (const b of bytes) {
      nibbles.push(((b >> 4) & 0xf).toString(16), (b & 0xf).toString(16))
    }

    return nibbles.reverse().join('.') + '.ip6.arpa'
  }

  return null
}

function parseCIDR(cidr: string, family: string): [number[], number] {
  const isDefault = cidr === 'default'
  const raw = isDefault ? (family === 'ipv4' ? '0.0.0.0' : '::') : (cidr.includes('/') ? cidr.split('/')[0] : cidr)
  const pfx = isDefault ? 0 : (cidr.includes('/') ? parseInt(cidr.split('/')[1]) : (family === 'ipv4' ? 32 : 128))
  const bytes = family === 'ipv4' ? raw.split('.').map(Number) : expandIPv6(raw)
  return [bytes, pfx]
}

export function compareIPRoutes(
  a: AShape,
  b: BShape,
): number {
  if (a.family !== b.family) return a.family === 'ipv4' ? -1 : 1
  const [aBytes, aPfx] = parseCIDR(a.dst, a.family)
  const [bBytes, bPfx] = parseCIDR(b.dst, b.family)
  if (aPfx !== bPfx) return aPfx - bPfx
  for (let i = 0; i < Math.min(aBytes.length, bBytes.length); i++) {
    if (aBytes[i] !== bBytes[i]) return aBytes[i] - bBytes[i]
  }
  return 0
}
