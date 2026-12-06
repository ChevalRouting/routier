import type { TypesFriendInfo as FriendInfo, TypesFriendStatus as FriendStatus } from '@/api'
import { selfApi } from '@/lib/client'
import { useDataVersion } from '@/lib/dataVersion'
import {
  SELF,
  friendBaseUrl,
  getActiveInstance,
  subscribeInstance,
  switchInstance,
  type Instance,
} from '@/lib/instance'
import { useFetch } from '@/lib/useFetch'
import { cn, type MenuSection } from 'cheval-ui'
import { Server } from 'lucide-react'
import { useEffect, useState } from 'react'

type IconShape = { className?: string }

export function useActiveInstance(): Instance {
  const [inst, setInst] = useState(getActiveInstance)
  useEffect(() => subscribeInstance(setInst), [])
  return inst
}

function ReachableIcon({ className }: IconShape) {
  return <span className={cn('grid place-items-center', className)}><span className="h-2 w-2 rounded-full bg-success" /></span>
}

function UnreachableIcon({ className }: IconShape) {
  return <span className={cn('grid place-items-center', className)}><span className="h-2 w-2 rounded-full bg-danger" /></span>
}

function UnknownIcon({ className }: IconShape) {
  return <span className={cn('grid place-items-center', className)}><span className="h-2 w-2 rounded-full bg-muted-foreground/40" /></span>
}

function reachabilityIcon(reachable?: boolean) {
  if (reachable === undefined) return UnknownIcon
  return reachable ? ReachableIcon : UnreachableIcon
}

export function friendInstance(friend: FriendInfo): Instance {
  return { id: friend.name, label: friend.hostname || friend.name, baseUrl: friendBaseUrl(friend.name) }
}

export function useInstanceMenu(): MenuSection {
  const { bump } = useDataVersion()
  const active = useActiveInstance()
  const { data: friends } = useFetch<FriendInfo[]>(() => selfApi.apiFriendsGet())
  const { data: statuses } = useFetch<FriendStatus[]>(() => selfApi.apiFriendsStatusGet())
  const reachable = new Map((statuses ?? []).map((s) => [s.name, s.reachable]))

  const select = (inst: Instance) => {
    if (inst.id === active.id) return
    switchInstance(inst)
    bump()
  }

  return {
    title: 'Instance',
    items: [
      { key: 'instance-self', label: SELF.label, icon: Server, checked: active.id === SELF.id, onSelect: () => select(SELF) },
      ...(friends ?? []).map((friend) => ({
        key: `instance-${friend.name}`,
        label: friend.hostname || friend.name,
        icon: reachabilityIcon(reachable.get(friend.name)),
        checked: active.id === friend.name,
        onSelect: () => select(friendInstance(friend)),
      })),
    ],
  }
}
