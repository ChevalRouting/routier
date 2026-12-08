# Installation

Routier targets Alpine Linux. It ships as a signed `apk` package for an
existing box, and as installation media that install Alpine and Routier onto
a disk.

## Installation media

The installer ISO is published for `x86_64` and `aarch64`:
[`routier-latest-x86_64.iso`](%%REPO_URL%%/iso/routier-latest-x86_64.iso) and
[`routier-latest-aarch64.iso`](%%REPO_URL%%/iso/routier-latest-aarch64.iso).
Each release is also kept as `routier-installer-<version>-r<release>-<arch>.iso`
in the same directory. The installer of the latest nightly build, which installs
a system on the nightly channel, is
[`routier-latest-nightly-x86_64.iso`](%%REPO_URL%%/iso/nightly/routier-latest-nightly-x86_64.iso) or
[`routier-latest-nightly-aarch64.iso`](%%REPO_URL%%/iso/nightly/routier-latest-nightly-aarch64.iso).

For virtual machines, the lighter
[`routier-latest-installer-virt-x86_64.iso`](%%REPO_URL%%/iso/routier-latest-installer-virt-x86_64.iso)
and
[`routier-latest-installer-virt-aarch64.iso`](%%REPO_URL%%/iso/routier-latest-installer-virt-aarch64.iso)
use Alpine's `virt` kernel, which carries only the drivers of virtual hardware
and no firmware, and install a system that keeps that kernel. Use the regular
ISO on physical machines and for passed-through network cards.

Two kinds of ISO can be built (see [building.md](building.md)): the light
installer ISO that is published, and the appliance ISO, which runs the whole
stack from memory. Both bring every network interface up with DHCP at boot and
start the web UI.

The console shows where to reach it and a one-time password, regenerated on
every live boot:

```
  This system runs from the installation media.

  Install from a browser:
    https://192.0.2.10:8080
  Sign in as routier with the password mB5avGD5ML6xT3FH

  Or install from this console: setup-routier
```

After signing in, the web UI offers to install to a disk. On the appliance
ISO it can also continue without installing, which runs the onboarding wizard
on the live system; changes are lost on restart. The installation steps:

1. pick the target disk (the installation media itself cannot be selected),
2. set the hostname, the timezone and the admin password of the installed
   system,
3. confirm that the disk is erased, then follow the installation log,
4. remove the installation media and restart.

The installed system brings every interface up with DHCP and starts the
onboarding wizard after signing in as `routier` with the chosen password.

On the console, `setup-routier` asks the same questions interactively, plus
the role of each interface. `routier setup --disk /dev/sda --hostname edge
--timezone UTC --password-stdin --no-reboot` installs without prompts.

## Cloud images

Every release publishes a UEFI qcow2 image,
[`routier-latest-cloud-x86_64.qcow2`](%%REPO_URL%%/cloud/routier-latest-cloud-x86_64.qcow2)
and
[`routier-latest-cloud-aarch64.qcow2`](%%REPO_URL%%/cloud/routier-latest-cloud-aarch64.qcow2),
with Alpine on the `virt` kernel, Routier, cloud-init and sshd already
installed; `task cloud` builds the same image (see [building.md](building.md)). The root filesystem grows to the size of
the instance disk on first boot, and the serial console is enabled.

cloud-init configures the network and the default `alpine` user, which signs
in over SSH with the keys from the user-data and has passwordless `doas`. A
`routier` key in the user-data provisions Routier on the
first boot of each instance:

```yaml
#cloud-config
ssh_authorized_keys:
  - ssh-ed25519 AAAA... admin@example
routier:
  password: a-long-admin-password
  config:
    version: v5.0.0
    hostname: edge
    interfaces:
      wan:
        select: eth[0]
        addresses: [dhcp]
```

- `password` sets the password of the `routier` web UI user. Without it, a
  one-time password is generated and printed on the serial console, and the
  web UI asks to change it at first login.
- `config` is a Routier configuration, as a mapping or as a YAML string. It is
  validated, written to `/etc/routier/config.yml` and applied. Routier then
  takes over networking (see [Host network takeover](#host-network-takeover))
  and cloud-init stops rendering the network
  (`/etc/cloud/cloud.cfg.d/99-routier-network.cfg`). The onboarding wizard is
  skipped.

- `cibi` joins a [cibi](https://github.com/ChevalRouting/cibi) fleet manager
  with a one-time enrollment code from cibi's Routiers page:

  ```yaml
  routier:
    cibi:
      server: https://cibi.example.com
      code: 4BAY-RPCI-R57U-SXRP-KPE7-HEWJ
  ```

  Once the web server is up, Routier creates an API key named
  `cibi <date>`, sends it to cibi with its identity, and cibi connects back
  to check the identity before registering it. `url` sets the address cibi
  reaches the routier at (by default the address cibi sees, on `port`, 8080
  by default), and `insecure: true` accepts any certificate from cibi. A
  failed attempt is retried every 30 seconds for a day; a code cibi refuses
  stops it. The same join runs by hand with
  `routier cibi join https://cibi.example.com <code>`.

Without `config`, cloud-init keeps managing the network and the web UI starts
with the onboarding wizard, as after a package install. The section is applied
once per instance id: later changes made in the web UI are kept across
reboots, while a new instance id (an instance launched from a snapshot, for
example) applies the section again and replaces the configuration.
cloud-init reports `routier` as an unknown key in its schema validation
warning; the warning is harmless.

## Package install

Routier's dependencies (FRR, Kea, keepalived, radvd, and more) come from
Alpine's community repository, so enable it first:

```bash
setup-apkrepos -c -1
wget -qO /etc/apk/keys/routier.rsa.pub %%REPO_URL%%/routier.rsa.pub
echo %%REPO_URL%%/v$(cut -d. -f1,2 /etc/alpine-release)/nightly >> /etc/apk/repositories
apk update && apk add routier
```

`nightly` follows every change on the main branch and keeps its last three
builds; `stable` holds tagged releases once they exist (replace `nightly` with
`stable` in the line above). Packages are built per Alpine release, so the
channel sits under the release branch (`v3.24/nightly`); see
[Alpine release upgrade](#alpine-release-upgrade) to move to the next one. Keeping the channel in `/etc/apk/repositories` lets
`apk upgrade` and the System › General › Updates page install new builds. The
ISOs and cloud images list the channel they were built from.

The package installs:

- `/usr/bin/routier` (setuid root, group `wheel`, mode 4750: the daemon runs
  it as root, `wheel` members can escalate through it, everyone else cannot
  run it),
- OpenRC services `routier`, `routier-ui` and `routier-net`,
- a crontab entry for the rollback watchdog.

Installing does not touch the host's network. `post-install` creates the
`routier` user, generates a one-time password for it, starts the web UI and
prints where to reach it:

```
routier installed. Networking is unchanged until you apply and confirm a configuration.

Web UI:
  https://192.0.2.10:8080

Login: routier / mB5avGD5ML6xT3FH
(one-time password, changed at first login)
```

The password is also kept in `/var/lib/routier/ui-seed-password` until it is
changed. If a `routier` user already exists, its password is left as is.

## First run

Log in to the web UI with the printed credentials. A fresh installation starts
with an onboarding wizard:

1. change the admin password,
2. set the hostname,
3. review the interfaces, pre-filled from the host's current network: the
   interface holding the default route becomes the Internet uplink (DHCP if a
   DHCP client runs on it, otherwise its static address, gateway and DNS
   servers), and other statically addressed interfaces become local networks,
4. review and apply.

Every step maps to plain config sections, so the wizard can also be skipped by
writing `/etc/routier/config.yml` by hand and running `routier apply`.

### Host network takeover

Routier manages interfaces through netlink and service runlevels itself, so
Alpine's native `networking` (ifupdown) and `dhcpcd` services conflict with it.
Until a configuration is confirmed, the native stack stays in charge: an apply
that is not confirmed within 60 seconds rolls back, and the `routier` boot
service does not apply anything while native networking is enabled.

The first confirmed apply hands networking over:

1. the host's network configuration (`/etc/network/interfaces`, dhcpcd,
   resolv.conf, wpa_supplicant, sysctl, nftables, FRR) is backed up to
   `/var/lib/routier/host-backup/<timestamp>/`, with a manifest and a
   generated `restore.sh`, and `host-backup/latest` points to it;
2. the native network services are removed from the boot and default
   runlevels (they keep running until the next reboot), and
   `/etc/network/interfaces` is reduced to the loopback;
3. `/var/lib/routier/taken-over` records that the handover happened.

`routier takeover` runs the same handover by hand. It requires an existing
`/etc/routier/config.yml` unless `--force` is given.

## Removal

```bash
apk del routier routier-openrc
```

`pre-deinstall` stops and removes the Routier services. If the host was taken
over, it runs `host-backup/latest/restore.sh`, which restores the backed up
files and re-enables the native network services; reboot to return to them.
`/etc/routier` and `/var/lib/routier` are kept.

## Upgrades

System › General › Updates in the web UI lists pending package updates and installs
them, including Routier itself. From a shell:

```bash
apk update && apk upgrade routier
```

Routier owns `/boot/grub/grub.cfg` on disk installs. The package sets
`disable_trigger=1` in `/etc/update-grub.conf` so Alpine's grub trigger does not
replace it, and an apk commit hook rewrites it for the installed kernel after
every kernel change, restoring it if anything regenerated it during the
transaction.

Config, database and backups are never touched by an upgrade. Peer-facing
protocol changes are not negotiated, so friend nodes are expected to run the
same version and upgrade together.

### Package configuration

Without a `packages` section, Routier leaves `/etc/apk/repositories`,
`/etc/apk/config` and `/etc/apk/keys` as they are and runs apk directly. With
the section, it owns the apk configuration: apply renders the files below, and
`routier plan`, confirm and rollback cover them like any other generated file.
The same settings are under System › General › Packages in the web UI.

New installs come with the section: the first configuration written by the
ISO, the cloud image, `setup-routier` and the onboarding of a package install
carries `packages.repositories` derived from the `/etc/apk/repositories` the
build or the installer wrote, so the routier channel matches the build
(`nightly` or `stable`) and the rendered file has the same lines. A file that
the section cannot reproduce line for line (an empty offline image, an
unusual layout) leaves the section out. Existing configurations are not
migrated, and a configuration supplied in cloud-init user-data is used as
given.

```yaml
packages:
  vrf: mgmt
  proxy: http://proxy.example.net:3128
  timeout: 120
  cache: true
  repositories:
    mirror: https://dl-cdn.alpinelinux.org/alpine
    alpine: [main, community]
    testing: false
    routier:
      url: https://routier.example.net/repo
      channel: stable
    extra:
      - "@local https://packages.example.net/alpine"
  keys:
    builder@example.net-6165ee59: |
      -----BEGIN PUBLIC KEY-----
      ...
      -----END PUBLIC KEY-----
```

| Key | Default | Effect |
|-----|---------|--------|
| `vrf` | none | runs the apk commands that reach the network as `ip vrf exec <vrf> apk ...`; the VRF must be declared in `vrfs` |
| `proxy` | none | HTTP or HTTPS proxy URL, passed as `http_proxy` and `https_proxy` to the apk commands Routier runs |
| `timeout` | apk default (60) | `timeout` in `/etc/apk/config`, in seconds without progress |
| `cache` | `false` | `cache-packages` in `/etc/apk/config`: keeps downloaded packages in `/var/cache/apk` |
| `repositories` | not managed | renders `/etc/apk/repositories` (see below) |
| `keys` | none | trusted signing keys, written as `/etc/apk/keys/<name>.rsa.pub` |

`vrf` is needed when the repositories are only reachable through a VRF device:
with `net.ipv4.tcp_l3mdev_accept=0`, a process in the default VRF cannot
complete a TCP connection over routes that point into a VRF. The resolver has
to work inside that VRF too, so `dns.nameservers` must list a nameserver
reachable there. `routier update`, `routier upgrade`, `routier upgrade
--release` and the Updates page all use it; `apk version` only reads the local
index and runs directly.

`repositories` lists, in order:

- `<mirror>/<branch>/<component>` for each `alpine` component (`main`,
  `community`);
- `@testing <mirror>/edge/testing` when `testing` is set; the tag keeps those
  packages out unless they are requested as `name@testing`;
- `<url>/<branch>/<channel>` for the Routier repository (`url` defaults to
  `%%REPO_URL%%`, `channel` to `nightly`; `none` leaves the line out, for
  routers updated with `task deploy`);
- each `extra` entry as written: an `http`, `https` or `file` URL or an
  absolute path, optionally preceded by an `@tag`.

`<branch>` is derived from `/etc/alpine-release` (`v3.24`), so the file follows
the installed release. Removing `repositories` stops the rendering and keeps
the last rendered file; removing a key from `keys` leaves its file in
`/etc/apk/keys`, delete it by hand.

`proxy` reaches only the apk commands Routier runs. apk reads a proxy from the
environment only, so a manual `apk` run needs `http_proxy` and `https_proxy`
exported in the shell. Credentials in the proxy URL are stored in the
configuration in clear text.

### Alpine release upgrade

`apk upgrade` stays within the Alpine release of `/etc/apk/repositories`.
`routier upgrade --release X.Y` moves an installed router to the next release:

```bash
routier upgrade --release 3.24 --packages /tmp/routier-deploy.XXXX/repo --dry-run
routier upgrade --release 3.24 --packages /tmp/routier-deploy.XXXX/repo
reboot
```

1. It refuses on the live image, while an apply waits for confirmation, while
   another upgrade runs, and for any target other than the next release
   (`3.23` to `3.24`, no downgrades, no skipped releases) that this routier
   has packages for (one `kernels/<release>` pin file each).
2. Preflight, without changing the system: it rewrites the repositories in a
   temporary file (Alpine mirror lines and routier channel lines move from
   `v3.23` to `v3.24`, other lines stay), runs `apk update` against it, then
   `apk upgrade --available --simulate` with the `--packages` repository
   added. It aborts if apk finds a conflict, if `alpine-release` does not move
   to the target, or if `routier`, `routier-openrc` and the installed
   `routier-kernel-<flavor>` would not be replaced by a build for the target.
   It prints the plan: package counts, the kernel, FRR and routier changes,
   and the packages downgraded to the target build (keepalived on 3.24 has a
   lower package release than on 3.23, hence `--available`). `--dry-run`
   stops here.
3. It writes a configuration backup to
   `/var/lib/routier/backups/routier-backup-before-alpine-<release>-<time>.tar.zst`
   (`--backup-dir`) and prints the latest config snapshot.
4. It keeps the old repositories file as `/etc/apk/repositories.v3.23`, writes
   the rewritten one, runs `apk update`, then `apk upgrade --available`
   with `--repository <packages>` in one transaction. A failure before the
   transaction restores the repositories file.
5. The apk commit hook and an explicit pass afterwards rewrite
   `/boot/grub/grub.cfg` for the new kernel; without a routier-managed
   `grub.cfg` (a container, another bootloader) the step is skipped and
   reported.
6. A reboot is required. `--reboot` reboots right away; at boot
   `routier boot` applies the configuration with the new FRR.

`--packages` is a signed apk repository: a directory with
`<arch>/APKINDEX.tar.gz` signed by a key in `/etc/apk/keys`.
`task deploy UPGRADE_RELEASE=3.24` stages exactly that from the build machine
and runs the dry run (see [building.md](building.md#deploy-directly-to-a-router)).
Routers that follow a channel of the public repository get routier from the
rewritten channel line and need no `--packages`. Output goes to
`/var/lib/routier/upgrade.log` (`--log`).

When `packages.repositories` is set, the preflight and the upgrade do not
rewrite the existing lines: they render the managed repositories for the
target release, which is the file the next apply renders after the upgrade.
With `packages.vrf`, every apk command of the upgrade runs in that VRF.

Alpine merges new default configuration as `*.apk-new` files next to the
kept ones (`/etc/passwd.apk-new`, `/etc/hosts.apk-new` and so on); review
them after the upgrade, Routier does not read them.

An Alpine release cannot be rolled back with apk. If the transaction fails,
the command prints the repository files, the command to retry or inspect it,
and the rollback: reinstall the previous release from its routier ISO, then
`routier restore <backup>`. Keep that ISO and a copy of the backup off the
router before upgrading.
