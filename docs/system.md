# System (hostname, DNS, SSH, sysctl, users, services)

These sections cover host-level configuration. UI: **System** group.

## Hostname

```yaml
hostname: gw1
```

## DNS

```yaml
dns:
  nameservers: ["1.1.1.1", "2606:4700:4700::1111"]
  search: ["example.com"]
```

These keys configure `/etc/resolv.conf` only - what the router itself resolves
against. They are unrelated to the DNS server Routier can run for the network,
which lives under `dns.server` and is documented in [dns.md](dns.md).

## SSH

```yaml
ssh:
  port: 22
  permit_root_login: "no"
  password_auth: "no"
  pubkey_auth: "yes"
  allow_users: [admin]
```

Fields: `port`, `permit_root_login`, `password_auth`, `pubkey_auth`,
`allow_tcp_forwarding`, `x11_forwarding`, `max_auth_tries`,
`login_grace_time`, `client_alive_interval`, `client_alive_count_max`,
`allow_users`, `allow_groups`, `banner`.

These settings are written to `/etc/ssh/sshd_config.d/routier.conf` and apply
to the system sshd service, which listens in the default VRF.

### SSH in VRFs

```yaml
vrfs:
  mgmt: {table: 1001}

interfaces:
  oob:
    device: eth3
    vrf: mgmt
    addresses: ["192.0.2.10/24"]

ssh:
  password_auth: "no"
  vrfs:
    mgmt:
      enabled: true
      listen: ["iface(oob)"]
      allow_inbound: [oob]
```

`ssh.vrfs` maps an existing VRF name to an sshd instance of its own. Each
entry takes the same fields as `ssh`, plus `enabled`, `listen`,
`allow_inbound` and `disable_auto_rules`. Fields left unset inherit the value
from `ssh`; `allow_users` and `allow_groups` replace the inherited list rather
than extending it.

Each enabled instance runs `sshd` through `ip vrf exec`, so its listening
sockets belong to that VRF. Its configuration is written to
`/etc/ssh/vrfs/<name>/sshd_config` and is complete on its own: the merged
settings, one `ListenAddress` per resolved `listen` entry, the host keys of
the system sshd (`/etc/ssh/ssh_host_*_key`), and a PID file under
`/etc/ssh/vrfs/<name>/run/`. Listen addresses must belong to interfaces in the
named VRF. Without `listen`, the instance accepts connections on every address
of the VRF.

The system sshd service and its configuration are not changed by these
instances and keep serving the default VRF. Instances on the same port as the
system sshd rely on `net.ipv4.tcp_l3mdev_accept` staying at its default of
`0`, which keeps default-VRF sockets from accepting connections that arrive in
a VRF.

Apply validates each configuration with `sshd -t`, starts missing instances
and reloads running ones with SIGHUP. Removing or disabling an entry stops its
listener; sessions already open through it stay up until they end. Reapplying,
including the apply at boot, restarts instances that are missing. An instance
that fails to start fails the apply. Without `ssh.vrfs` entries, apply starts
and stops nothing.

Sessions opened through a VRF instance run inside that VRF. Commands started
from such a shell, including `ping`, `ssh` and package downloads, resolve
routes in the VRF table, so outbound traffic follows the routes and route
leaks of that VRF rather than the default table. Open a session through the
system sshd for default-VRF traffic.

Use `allow_inbound` with interfaces of the VRF to accept SSH from their
subnets in the generated firewall, or write explicit rules matching the VRF
device as the input interface (`iifname "mgmt"`). The host needs Linux VRF process support
(`ip vrf exec` and its cgroup support).

Friend hello reports `ssh_vrf: true`, so fleet controllers can refuse to stage
these settings on routers that do not support them.

## sysctl

```yaml
sysctl:
  net.ipv4.ip_forward: "1"
  net.ipv6.conf.all.forwarding: "1"
```

A map of kernel sysctl keys to values.

## Users

```yaml
users:
  admin:
    uid: 1000
    shell: /bin/bash
    groups: [wheel]
    ssh_keys: ["ssh-ed25519 AAAA..."]
    password_hash: "$6$..."
```

Fields: `uid`, `shell`, `home`, `groups`, `ssh_keys`, `system`,
`password_hash`. Note that UI accounts (web login) are managed separately from
these system users.

## Services

```yaml
services:
  chrony:
    enable: true
    after: network
    configs:
      - { src: chrony.conf.tmpl, ... }
```

Each service has `enable`, an optional `after` ordering hint, and `configs`
(config files rendered from templates in the user template dir).

## Other host settings

- `boot_modules` - kernel modules to load at boot.
- `gai` - `gai.conf` address-selection policy (IPv4/IPv6 preference).
- `logging` - logging configuration.
