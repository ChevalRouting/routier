# Architecture

Routier turns one declarative YAML document into a running router. Whether a
change comes from the CLI, the web UI, or the REST API, it flows through the
same pipeline.

## The pipeline

```
config.yml ─▶ load + validate ─▶ resolve ─▶ render ─▶ apply ─▶ verify/rollback
```

1. **Load and validate** (`pkg/config`). The YAML is parsed into typed Go
   structs and validated: referential integrity (a subnet's interface must
   exist, a route map referenced by a neighbor must be defined), value checks
   (IPs, CIDRs, ASNs, ports), and cross-section rules.
2. **Resolve** (`pkg/config`, `pkg/friends`). Interface selectors
   (`prefix[idx]`, `mac(...)`) are resolved to real device names, and
   friend-published variables are interpolated into the config.
3. **Render** (`pkg/render`). The config becomes concrete artifacts: FRR
   configuration, an nftables ruleset, wg-quick files, Kea DHCP server
   configs, the BIND configuration and its zone files, keepalived, radvd,
   lldpd, conntrackd, sshd, sysctl and more. Rendering is pure: no system state is
   touched, which is what makes `routier plan` safe to run anywhere.
4. **Apply** (`pkg/apply`, `pkg/managers`, `pkg/svc`). Artifacts are written
   and services reloaded under a global apply lock (an in-process mutex plus a
   file lock, so the CLI and the daemon cannot race each other).
5. **Verify or roll back**. Interactive applies arm a watchdog; if the
   operator does not confirm within the timeout, the previous state is
   restored.

## Apply, in order

`managers.ApplyConfig` performs the steps below. The ordering is deliberate:

1. Hostname, users and `/etc/resolv.conf` are applied first.
2. Every artifact whose content changed is written; before the first write, a
   **snapshot** of the previous file contents (plus the last-applied config)
   is saved under `/var/lib/routier/snapshots/`.
3. **Netlink reconcile** creates and configures links, VLANs, bridges, VRFs,
   addresses and routes. It runs before sysctl so per-interface sysctl keys
   have an interface to attach to. VPNs are applied after base links are
   created and before addresses, static routes, firewall rules and dependent
   services: kernel IP tunnels first, then WireGuard interfaces, then bridge
   and VRF attachment.
4. **sysctl and nftables** load next, before any routing daemon starts, so
   traffic is never forwarded through a box whose firewall is not in place.
   The ruleset is validated with `nft -c` before it is loaded.
5. **FRR** is validated (`vtysh -C`), then reloaded in place when possible,
   and restarted when the daemon set changed.
6. keepalived, radvd, lldpd, conntrackd, sshd and WireGuard interfaces follow.
   Managed WireGuard interfaces that left the config are torn down with
   `wg-quick down` so their PostDown hooks run.
7. **BIND** comes next, over its rndc control channel: a per-zone reload when
   only zone data changed, `rndc reconfig` when the configuration changed, and
   a service reload or restart only as a fallback. Zone files are validated
   with `named-checkzone` before they are written and the rendered `named.conf`
   with `named-checkconf` after, since it references the zone files by absolute
   path. See [dns.md](dns.md).
8. **Kea DHCP** is the last service reloaded, via `config-reload` on its
   control socket so active leases survive; a failed reload falls back to a
   restart. Validation failures abort the apply like any other service. It runs
   after BIND so the resolver is answering before DHCP starts handing out
   its address to clients.
9. Services that are no longer needed are stopped and removed from the boot
   runlevel; newly needed ones are started and enabled.

Any fatal error rolls the snapshot back: previous
file contents are restored, affected services reloaded again, and netlink is
reconciled against the **previous** config. That previous config is read from
the restored `/var/lib/routier/last-applied.yml`, not from the current
`config.yml`, which may already hold the new (broken) config.

A rollback tears down the WireGuard interfaces of the rolled back config
before anything else, with `wg-quick down` on a temporary copy of the config
that brought them up (the restored file may no longer exist), and deletes the
link if it survives. It always reloads the restored nftables ruleset, even when
the file on disk did not change, and loads it again on its own if the reload of
the services fails part way. Proxy neighbors and the `proxy_ndp` keys routier
sets follow the restored config through the netlink reconcile.

## Watchdog

An apply from the web UI or API arms a pending state with a timeout. The
`routier watchdog` cron job rolls back automatically if the operator never
confirms, so it is safe to apply a config that might cut off remote access: if
it does, the previous state is restored after the timeout. Confirming
(`routier confirm` / `POST /api/apply/confirm`) clears the pending state and
commits.

A rollback never rewrites `config.yml`. What the file holds depends on who
wrote it:

* An apply from the web UI, the API, a macro, a friend or a backup restore
  keeps the new config in the pending state and writes it to `config.yml` only
  when the apply is confirmed. Until then the file still holds the last
  confirmed config, so a rollback has nothing to undo there and a reboot during
  the window boots the confirmed config. An apply that does not arm the
  watchdog writes the file as soon as it succeeds.
* `routier apply` and `routier edit` apply the file the operator wrote. A
  rollback reverts the services and leaves the file as edited, so it can be
  fixed and applied again.

While an apply waits for confirmation, a new apply and direct config writes
such as friend pairing are refused; confirm or roll back first. `routier boot`
discards a pending apply, since it applies the confirmed config.

## Staging and promotion

The web UI edits a **per-user staging copy** of the config; changes take
effect only when applied. Apply validates the staged config and applies it;
the staged config is promoted to `/etc/routier/config.yml` when the apply is
confirmed. A failed apply leaves the committed file untouched. The staging
copy survives until the apply is confirmed: if the watchdog rolls back instead,
the staged changes show up as pending again and the apply can be retried. The
REST API v1 uses sessions with the same property: the committed config is
always the single YAML file, and only a confirmed apply writes it.

## Boot

At boot, `routier boot` renders and reloads everything, with no watchdog.

## Repository layout

| Path | Contents |
|------|----------|
| `cmd/routier` | CLI and daemon entry point |
| `cmd/routier-ui` | Web UI server entry point |
| `pkg/config` | Config types, loading, validation, selectors |
| `pkg/render` | Template rendering of all artifacts |
| `pkg/apply` | File writing, snapshots, rollback |
| `pkg/managers` | Apply orchestration, apply lock, pending/watchdog, rollback, boot, friend sync |
| `pkg/svc` | Service control, reload ordering, service reconciliation |
| `pkg/net/netlink` | Link/address/route reconciliation |
| `pkg/server/api` | HTTP APIs (web/UI and REST v1), embedded web app |
| `pkg/friends` | Peer router protocol (poll, pairing, variables) |
| `pkg/daemon/kea` | Kea DHCP control-socket client |
| `pkg/daemon/bind` | BIND rndc client and runtime inspection |
| `pkg/db` | SQLite storage, embedded migrations and the sqlc-backed persistence facade |

Related packages are grouped by concern: `pkg/net` (netlink, iproute, probe,
ipcalc), `pkg/daemon` (kea, bind, dhcpcd, keepalived, vtysh), `pkg/telemetry`
(stats, bondstat, lldp, conntrack), `pkg/server` (api, client, mcpserver),
`pkg/auth` (identity, unixauth), `pkg/state` (applylog, failures, backup) and
`pkg/host` (boot, motd, updates).
| `web/` | React/TypeScript frontend |
| `tests/` | Integration tests with a mocked service runner |
