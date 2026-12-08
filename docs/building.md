# Building and testing packages

Routier ships as a signed Alpine `apk`. Everything builds inside a podman
container, so the host only needs `podman`, `task` and `git`; any Linux
distro works.

## Build the packages

```bash
git clone %%GITHUB_URL%% && cd routier
task apk VERSION=0.5.4
```

What happens:

1. `task builder` builds the Alpine builder image from the repo `Dockerfile`
   (done automatically on first run).
2. A signing key pair `routier.rsa` / `routier.rsa.pub` is generated at the
   repo root if none exists. Keep the private key out of git (it is ignored)
   and reuse the same key for every build you publish; after a key change,
   clients refuse the repository.
3. `scripts/mkpkg.sh` runs `abuild` in the container: it builds the Go
   binaries with the embedded web UI (`EMBED=1`), packages `routier` and
   `routier-openrc`, and signs them.

Signed packages land in `dist/<release>/<arch>/` (`dist/3.24/x86_64/`), so
builds for two Alpine releases never overwrite each other. Next to the
repository index of the directory, each build gets its own signed index,
`routier-<version>-r<release>.APKINDEX.tar.gz`, listing only its packages;
`task deploy UPGRADE_RELEASE=...` stages it as a one-build repository.
Builds made before this layout stay in `dist/<arch>/`.

`ALPINE_VERSION` in `Taskfile.yml` is the only place that names the Alpine
release; the builder image, the ISO mirror and the aports checkout
(`dist/aports-<release>`) follow it. Kernel pins are per release in
`kernels/<release>` (see [Kernel pins](#kernel-pins)); a release without such a
file does not build.

Useful variants:

```bash
task apk VERSION=0.5.4 RELEASE=1     # bump the -rN package release
task apk VERSION=0.5.4 LOCAL_ANYK=1  # build against a local ../anyk checkout
task apk VERSION=0.5.4 ALPINE_VERSION=3.23  # build for another Alpine release
task apk_debug VERSION=0.5.4         # interactive shell in the builder image
```

### Kernel pins

`kernels/<release>` lists one kernel per flavor as
`<flavor> <kernel version> <jool source>`, and the build produces
`routier-kernel-<flavor>` for each (see [NAT64](nat64.md#installation)).
`alpine` as the Jool source depends on Alpine's `jool-modules-<flavor>` for
that exact kernel; `build` compiles the Jool modules against the pinned kernel.
To move a release to new kernels, edit the file and build; the build installs
every listed kernel's headers and verifies each module's vermagic.
`scripts/test-kernel-apk.sh` checks a flavor's package in a disposable Alpine
container: module vermagic, ownership, the kernel pin and configuration
preservation.

## Patched FRR

`packaging/frr/<release>/` holds the FRR package source routier ships for an
Alpine release: the aports `community/frr` APKBUILD of that release with its
files, its `pkgrel` bumped, and the backported fixes as patches. For Alpine
3.24 it is the aports `3.24-stable` FRR with two backports:

- `evpn-import-ipv6-nexthop.patch`, FRR commit
  [`99df15ec40`](https://github.com/FRRouting/frr/commit/99df15ec40f04cd7dad0beed54dff183886be30c)
  ([PR #21958](https://github.com/FRRouting/frr/pull/21958), in FRR 10.7.0): without it, EVPN IPv4 routes imported into a VRF
  get next hop `0.0.0.0` when the VTEP is IPv6.
- `evpn-type5-withdraw-old-best.patch`, FRR commit
  [`31a432a529`](https://github.com/FRRouting/frr/commit/31a432a5298d01e29c049493f8a2638ade3e52a4)
  ([PR #23606](https://github.com/FRRouting/frr/pull/23606), master only): without it, a local type-5 route stays
  advertised with its old VTEP when the VRF best path of a prefix moves, until bgpd restarts.

The build options, LTO and the test suite are the official package's.

```bash
task frr VERSION=0.5.4 RELEASE=1     # ALPINE_VERSION selects packaging/frr/<release>
task frr VERSION=0.5.4 RELEASE=1 --force
```

FRR takes long to build, so `task apk` never builds it. `task frr` runs
`scripts/mkfrr.sh` in the builder image of `VERSION`/`RELEASE` (any existing
builder of the same Alpine release works), keeps the source tarball in
`dist/cache/distfiles`, builds in a tmpfs (`FRR_WORK_SIZE`, default `6g`;
empty builds on the container disk, about 2.5 GB) so nothing large lands on
the host disk, signs every package with `routier.rsa` and writes the
full Alpine split (`frr`, `frr-openrc`, `frr-pythontools`, `frr-rpki`,
`frr-snmp`, `frr-doc`, `frr-dbg`) to `dist/<release>/<arch>/`. It reindexes
that directory and writes `frr-<version>.APKINDEX.tar.gz`, a signed index of
the packages a router needs (everything except `-dbg` and `-doc`). The task is
skipped while that index exists; `--force` rebuilds. A release without
`packaging/frr/<release>` has no patched FRR.

The release workflow builds and publishes it (see
[Continuous publishing](#continuous-publishing)), so a router that follows a
routier channel gets the patched FRR with a plain `apk upgrade`, and an ISO
built in the same run installs it. `task frr` and
[`DEPLOY_FRR`](#deploy-directly-to-a-router) remain for local builds and for
routers that do not follow the repository.

apk installs the highest version any configured repository offers, whatever
the repository order, so the patched build wins only while its version is
above Alpine's: keep `pkgrel` above the `pkgrel` of the aports APKBUILD it is
based on. Tagged repositories (`frr@routier` in the world) are not used, as
every router would need the pin. The `packages` job of the workflow reads the
`frr` version of Alpine's `v<X.Y>/community/<arch>` index and fails when
Alpine's is not lower (`apk version -t`). When it fails, rebase the directory
on the new aports APKBUILD with a `pkgrel` above Alpine's, keeping the
backports that the new version still lacks, or drop the directory (and stop
deploying with `DEPLOY_FRR`) once Alpine ships an FRR that contains the fixes;
routers then move to Alpine's package with a plain `apk upgrade`, because its
version is higher.

## Offline builds

The apk and ISO builds normally reach the network for npm packages (`npm ci`)
and Alpine packages (the aports mirror). Prime both caches once while online:

```bash
task prefetch VERSION=0.5.4
```

This fills a gitignored cache under `dist/cache/`: `dist/cache/npm` (the npm
download cache) and `dist/cache/apkmirror/<arch>` (the full ISO package closure
with a routier-signed `APKINDEX.tar.gz`). `task prefetch` depends on `task apk`,
so routier's own packages exist first.

After that, both builds run without network access:

```bash
task apk VERSION=0.5.4              # npm ci --prefer-offline uses dist/cache/npm
task iso OFFLINE=1 VERSION=0.5.4   # mkimage uses the local mirror only
```

`OFFLINE=1` points the ISO build at `dist/cache/apkmirror` instead of the CDN
and fails if the mirror is missing. Without it, the ISO build uses the CDN as
before. Re-run `task prefetch` after changing npm or Go dependencies (a Go
dependency change also rebuilds the builder image, where Go modules are primed).
If an offline ISO build reports a missing Alpine package, add it to the fetch
list in `scripts/prefetch.sh` and re-run `task prefetch`.

### Persistent build cache

`BUILD_CACHE=<dir>` keeps downloads and build outputs between `task apk` and
`task iso-image` runs, outside the per-build `dist/`:

| Path | Mounted at | Content |
| --- | --- | --- |
| `<dir>/apk` | `/etc/apk/cache` | Alpine packages, the kernel `-dev` packages included |
| `<dir>/distfiles` | `/var/cache/distfiles` | abuild source downloads |
| `<dir>/npm` | `/var/cache/npm` | the npm download cache |
| `<dir>/go-build` | `/home/builder/.cache/go-build` | the Go build cache |
| `<dir>/aports-<alpine>-<flavor>` | `/aports` | the aports checkout, refreshed on each ISO build |
| `<dir>/frr/<version>-<key>` | | the router packages and build index of the patched FRR, used by the workflow only |

The directory is a path on the container engine's host. Without `BUILD_CACHE`,
builds use `dist/cache` and `dist/aports-<alpine>`. The release workflow sets
it to a per-architecture directory on its runners.

## Build the MCP binary

Build the standalone Linux MCP server and place it beside the other
architecture-specific artifacts:

```bash
task mcp VERSION=0.5.4
```

The output is `dist/<arch>/routier-mcp`. Override `ARCH=aarch64` or
`ARCH=x86_64` to select the target
architecture; the MCP server is built without CGO and can be copied directly
to another Linux host.

The MCP binary is a controller-side tool. It is deliberately not included in
the Routier APK or appliance ISO and should not run on a managed router.

By default the build uses the pinned development-tool container. To use the
Go installation on the host and avoid Docker entirely:

```bash
task mcp NATIVE=true VERSION=0.5.4
```

## Local repository

`task apk` leaves a signed repository in `dist/<release>/<arch>/`: the packages, a signed
`APKINDEX.tar.gz` and the public key. Serve `dist/<release>/` with any static HTTP
server to test an upgrade on a lab box, or lay it out like the public
repository with `task publish REPO_TARGET=/some/dir` (see
[Package repository](#package-repository)).

## Test a package

- `task test` runs `go vet` and the full test suite. The integration tests in
  `tests/` use a mocked service runner, so they exercise render/apply/rollback
  logic without touching the host (see [testing.md](testing.md)).
- `task iso VERSION=0.5.4` builds a bootable ISO that preinstalls the freshly
  built packages (clones Alpine aports on first run). `ARCH` selects the target
  CPU (`x86_64` or `aarch64`, default the build host) and `FLAVOR` selects the
  kernel: `lts` (Alpine long-term-support, bare metal), `virt` (VMs), or
  `stable` (mainline stable, from the community repo), default `lts`. The arch is
  encoded in the filename, so a mismatched arch will not boot the target
  hardware. `task iso-all` builds every arch/flavor combination.
  `task iso-image` builds the ISO from the packages already in `dist/` for
  `VERSION` and `RELEASE` instead of rebuilding them.
- `task iso FLAVOR=installer` builds a light installer ISO instead of the
  run-from-RAM appliance. The live system boots a minimal RAM footprint (disk
  tools, DHCP on every interface, the `routier` binary and the web UI, no
  router daemons), and the full appliance closure rides along as an on-media
  apk cache. Install from the web UI or with `setup-routier` on the console
  (see [installation.md](installation.md#installation-media)). This is the path
  for machines that cannot hold the full stack in a tmpfs.
- `task cloud VERSION=0.5.4` builds a UEFI qcow2 cloud image under
  `dist/cloud`, provisioned at boot by cloud-init (see
  [installation.md](installation.md#cloud-images)). The image is 2G and grows
  with the instance disk; `SIZE` and `KFLAVOR` (default `virt`) override the
  defaults. It needs a privileged container for loop devices.
- `task run-iso` boots the ISO in QEMU; `task run-disk` boots the installed
  disk image. This is the quickest way to test install, takeover, firstboot
  and onboarding end to end.
- To test an upgrade on a live box, point it at a repository (a
  [local one](#local-repository) or a channel) and run `apk upgrade routier`.

## Documentation site

```bash
task website-serve   # live-reload preview at http://localhost:3000
task website         # static build in website/build/
```

Host it anywhere static; for a custom domain, build with
`SITE_URL=%%SITE_URL%% task website`. Public URLs come from one place
(`website/src/remark/domains.ts`); override them with `SITE_URL` / `REPO_URL`.

### Versioning

The repo-root `docs/` is always the in-development version, edited in place. At
release time, snapshot it as a released version:

```bash
task website-version VERSION=0.5   # snapshot current docs as the 0.5 line
```

This writes `website/versioned_docs/version-0.5/` and updates
`website/versions.json`; commit both. Use the `MAJOR.MINOR` line, not the patch
version, so patch releases reuse the same docs.

Once at least one version exists, the in-development `docs/` is hidden from the
built site: `/docs` serves the newest released version and the navbar dropdown
switches between the released lines.

## Development tools and code generation

The host development prerequisites are Docker, Task, and Git. Go, sqlc, swag,
oapi-codegen, OpenAPI Generator, Java, and Node-based generation tools run from
the pinned `tools` image defined in `dev/docker-compose.yml`.

Build or refresh that image explicitly with:

```bash
task tools
```

The standard `task build`, `task test`, `task lint`, `task sqlc`, and
`task docs` targets use this image automatically. Named volumes retain Go build,
Go module, and npm download caches, while generated files remain owned by the
host user.

Pass `NATIVE=true` to any of these targets to run the corresponding Go, Node,
sqlc, swag, oapi-codegen, Java, and lint commands directly on the host instead.
The required commands must already be installed and available on `PATH`.

Database schema migrations and sqlc queries live under `pkg/db`. Regenerate the
committed Go package after changing either source:

```bash
task sqlc
```

`task generate-check` verifies that the committed generated package matches its
schema and query sources. Runtime database upgrades use the same embedded
migrations; sqlc is not required on an appliance.

## Package repository

The public repository is a tree of files in a directory, served by any static
HTTP server; `apk` checks the index signature:

```
%%REPO_URL%%/
  index.html                       how to add the repository; every directory has a listing page
  routier.rsa.pub                  public signing key
  v<X.Y>/nightly/<arch>/           builds of main for Alpine X.Y, the last 3 builds within 30 days
  v<X.Y>/stable/<arch>/            tagged releases (v*) for Alpine X.Y, kept; both channels also
                                   carry the patched FRR of that release
  nightly/<arch>/, stable/<arch>/  Alpine 3.23 builds at the old unversioned path
  iso/                             installation media, routier-latest-<arch>.iso and
                                   routier-latest-installer-virt-<arch>.iso
  iso/nightly/                     the latest nightly installer, routier-latest-nightly-<arch>.iso
  cloud/                           cloud-init qcow2 images, routier-latest-cloud-<arch>.qcow2
  state/releases/<arch>/<version>  last release number published for a version
```

Clients add a channel to `/etc/apk/repositories`, so `apk upgrade` and the
System › General › Updates page follow it:

```bash
wget -qO /etc/apk/keys/routier.rsa.pub %%REPO_URL%%/routier.rsa.pub
echo %%REPO_URL%%/v$(cut -d. -f1,2 /etc/alpine-release)/nightly >> /etc/apk/repositories
apk update && apk add routier
```

Packages link against one Alpine release and pin its kernels, so every
release has its own branch directory, like Alpine's own mirrors. Commands
that publish to `v3.23/<channel>` also update the unversioned `<channel>/`
path, so routers installed before this layout keep receiving 3.23 builds
without a change. `routier upgrade --release` moves both forms of the line
to the new branch (`.../repo/nightly` becomes `.../repo/v3.24/nightly`), and
`setup-routier` pins an unversioned line to the release it installs.

ISO and cloud builds write the same line, with their release branch, into the installed system:
`task iso CHANNEL=stable` follows the stable channel, and `PUBLIC_REPO_URL`
points the image at another repository. Offline ISOs (`OFFLINE=1`) list no
repository at all.

The scripts write into the directory named by `REPO_TARGET`:

```bash
export REPO_TARGET=/srv/public/repo
export SIGN_KEY=/path/to/routier.rsa
```

`SIGN_KEY` defaults to `routier.rsa` at the root of the work tree, next to
`routier.rsa.pub`. The private key never leaves the build machine. Set
`ALPINE_IMAGE` and `NODE_IMAGE` to use mirrored images.

### Release

```bash
sh scripts/release.sh
SITE_TARGET=/srv/public ISO_FLAVORS="installer lts" sh scripts/release.sh
REPO_HOST=publisher@repo.example.net sh scripts/release.sh
```

`scripts/release.sh` builds the checked out commit, which must have no local
changes:

1. it picks the channel and version: the tag without its `v` on the stable
   channel when the commit carries a `v*` tag, otherwise
   `<last tag>_git<commit count>` on the nightly channel (for example
   `0.5.4_git128`, monotonic and valid for an apk `pkgver`);
2. it reads the next release number of that version from
   `state/releases/<arch>/<version>`, 0 for a new version, so builders of
   different architectures number the same commit alike;
3. it builds and signs the packages with `task apk` and publishes them;
4. it builds each ISO flavor of `ISO_FLAVORS` (default `installer installer-virt`) and
   publishes it, under `iso/nightly/` on the nightly channel;
5. it builds the cloud-init qcow2 image with `task cloud` and publishes it,
   unless `CLOUD_IMAGE=0`;
6. it records the release number, so a rebuild of the same commit gets the
   next one;
7. with `SITE_TARGET`, it builds this documentation site and mirrors it there,
   leaving the `repo/` directory alone so the repository can live inside it.

With `REPO_HOST`, the release builds locally and publishes on another machine:
it streams the packages and the ISO over SSH (`REPO_SSH`, default `ssh`) to
`repo.sh receive` there, then runs the repository commands there. The SSH
login on that host must run `scripts/repo.sh` with the requested arguments,
for example through a forced command, so only one machine writes the
repository and the release counters stay in one place.

`VERSION`, `CHANNEL`, `RELEASE` and `ARCH` override the computed values.
`task publish REPO_TARGET=...` runs the same script.

### Continuous publishing

The Forgejo workflow in `.forgejo/workflows/release.yml` builds and publishes
both channels to the static file server that serves the site and the
repository:

- a push to `main` is a nightly build: version `VERSION` of the workflow
  (`1.0.0`) with the next release number, packages for both architectures in
  `v<X.Y>/nightly`, the `installer` ISO of each architecture in
  `iso/nightly/`, and the documentation site;
- a pushed `vX.Y.Z` or `vX.Y.Z-rN` tag is a stable release: version `X.Y.Z`,
  release 0 or `N`, packages in `v<X.Y>/stable`, the `installer` and
  `installer-virt` ISOs of both architectures in `iso/`, the documentation
  site, and a Forgejo release with the packages and the checksums of the packages and the ISOs;
  the release notes point at the ISOs on the static file server, so they are not stored twice.

Both kinds of build also publish the [patched FRR](#patched-frr) of
`packaging/frr/<X.Y>` to their channel. The `packages` job of each
architecture first checks that Alpine's `frr` is still older than the patched
build, then looks for the build in `$BUILD_CACHE/frr/<version>-<key>`, where
`<key>` is the start of the SHA-256 of `routier.rsa.pub`, so a new signing key
forces a rebuild. On a miss it runs `task frr` on the container disk
(`FRR_WORK_SIZE=` empty), which takes long, keeps the packages its build index
lists (everything but `-dbg` and `-doc`) in the cache and drops other cached
builds. It copies those packages and the index into `dist` before `task apk`,
so the `dist` index, the uploaded artifact and the ISOs include them.

`<X.Y>` is `ALPINE_VERSION` from `Taskfile.yml`. A nightly release number is
one above both the release counters of the published tree and the highest
`v<VERSION>-rN` tag, so nightly builds keep increasing and never reuse a
number a stable release took. A stable release raises the counters to its own
number. The workflow refuses a tag whose build number already exists on the
nightly channel; tag a higher release instead.

Publishing happens in two jobs that share a copy of the published tree on the
build runner. Each pulls the server's tree into it with `rsync --delete` (an
empty server is a valid starting point) and runs `scripts/repo.sh` against it.
`publish-packages` runs as soon as the packages are built, while the ISOs are
still building: `add` for each architecture, which also adds the FRR build, and
`counter set`, so a build can be tested with `apk upgrade` early. `publish`
follows the ISO builds: `iso`, then the site built with `scripts/build-site.sh`
and mirrored with `repo.sh site`. Both push the copy back with
`rsync --delete-delay --delay-updates`, so new packages appear
together with the index that lists them. The transfer is rsync over SSH to an
rsync module of the server, which should be the only module the publishing key
can reach.

The workflow reads these settings from the repository:

| Name | Kind | Content |
| --- | --- | --- |
| `STATIC_HOST` | variable | host name of the static file server |
| `STATIC_PUBLISH_USER` | variable | the login the server's rsync folders accept |
| `STATIC_KNOWN_HOSTS` | variable | its SSH host keys, in `known_hosts` format |
| `STATIC_PUBLISH_KEY` | secret | private SSH key of that login |
| `ROUTIER_RSA`, `ROUTIER_RSA_PUB` | secrets | the package signing key pair |

### Repository lifecycle

`scripts/repo.sh`, or `task repo REPO_TARGET=... -- <command>`, manages what
the release script published. It builds the `routier-repo` helper image from
`scripts/repo/Dockerfile` (Alpine with Python, abuild and openssl, based on
`ALPINE_IMAGE`) and runs `scripts/repo/repo.py` in it with `REPO_TARGET`
mounted. Set `REPO_IMAGE` to use an image built elsewhere instead. Commands
take a lock on `dist/.repo.lock` when `flock` is available.

| Command | Effect |
| --- | --- |
| `add <channel> <arch> <version> <release>` | publish the `routier`, `routier-openrc` and `routier-kernel-*` packages of a build from `dist/<X.Y>/<arch>` (or `dist/<arch>` for a bare channel) and the packages listed by each `frr-*.APKINDEX.tar.gz` there, then prune the channel |
| `remove <channel> <arch> <version>-r<release>` | drop a build from a channel |
| `promote <arch> <version>-r<release> [vX.Y]` | copy a nightly build into stable |
| `prune <channel> <arch>` | drop packages older than `KEEP_DAYS` (30 for nightly, never for stable) and, on nightly, every build but the newest `NIGHTLY_KEEP` (3, 0 keeps all) |
| `reindex <channel> <arch>` | rebuild and sign the index |
| `list` | list packages and images |
| `iso <arch> [flavor] [nightly]` | publish the newest `dist/iso` image of a flavor (default `installer`) as `routier-latest-<arch>.iso`, or `routier-latest-<flavor>-<arch>.iso` for other flavors, keeping `ISO_KEEP` (5) per flavor; with `nightly`, publish it under `iso/nightly/` as `routier-latest-nightly-<arch>.iso` (or `routier-latest-nightly-<flavor>-<arch>.iso`), keeping only that image, so nightly builds never prune stable media |
| `cloud <arch>` | publish the newest `dist/cloud` image as `routier-latest-cloud-<arch>.qcow2`, keeping `ISO_KEEP` (5) |
| `counter next <arch> <version>`, `counter set <arch> <version> <release>` | read or set the release counter |
| `site` | mirror `website/build` into the directory, deleting stale files but keeping `repo/` |
| `page` | rewrite the listing page of every directory, styled by `assets/browse-routier.html`; also done after every channel change and image upload |
| `receive` | unpack a tar of `<X.Y>/<arch>/*.apk`, `iso/*.iso` and `cloud/*.qcow2` from stdin into `dist/`, for `REPO_HOST` releases |

`<channel>` is `vX.Y/nightly` or `vX.Y/stable`; the release script passes
`v$ALPINE_VERSION/$CHANNEL`. A bare `nightly` or `stable` addresses the
unversioned path directly.

The FRR packages `add` publishes are exempt from pruning while a build index in
`dist` lists them, so the single FRR build stays in nightly however old it is;
an FRR build no longer listed ages out after `KEEP_DAYS` on nightly and stays
on stable. A package already published under the same name is kept as it is,
so adding the same FRR build again, even rebuilt, changes nothing. `promote`
copies only routier packages; stable receives FRR when a tag is built.

Channel changes publish new packages first, the signed index next and delete
pruned packages last, so clients never see an index that names a missing
package.

## Task runner

Build commands are defined in `Taskfile.yml` (Task v3, see the
[installation guide](https://taskfile.dev/docs/installation)).
Run `task --list` to see the available commands; running `task` builds all binaries.
Options retain the `NAME=value` syntax, for example `task build NATIVE=true EMBED=1`.
Individual binaries can be built with `task build-routier` or `task build-routier-ui`.
Container builds remain the default; `NATIVE=true` uses tools installed on the host.
Packaging allocates a terminal only when run interactively; set `PODMAN_TTY=`
to disable it explicitly or `PODMAN_TTY=-it` to force it.

## Deploy directly to a router

```bash
task deploy HOST=root@router VERSION=0.5.4 RELEASE=1
```

`HOST` accepts an SSH config alias or `user@host`; SSH config controls the port,
identity file, and jump host. Deployment detects the remote architecture and
Alpine release (`/etc/alpine-release`) and reuses the `routier`,
`routier-openrc` and `routier-kernel-<flavor>` APKs in `dist/<release>/<arch>/`
matching the exact `VERSION` and `RELEASE`. It builds them for that release
(`ALPINE_VERSION=<release>`) only if one is missing, then uploads them with the
public signing key and installs them with `apk add --upgrade`.

Deployment never installs a build for another Alpine release: `DEPLOY_ALPINE=X.Y`
states the release you expect and is refused when the router runs another
one, and the kernel package must depend on the kernel that `kernels/<release>`
pins, which catches packages copied into the wrong directory.

`UPGRADE_RELEASE=X.Y` prepares an [Alpine release upgrade](installation.md#alpine-release-upgrade)
instead of installing: it builds for X.Y if needed, uploads the build's packages
and its own signed index as a one-build repository under
`/tmp/routier-deploy.*/repo/<arch>/`, installs the public key and runs
`routier upgrade --release X.Y --packages <dir> --dry-run` on the router. It
then prints the command to run there; the staged files stay until reboot. The
installed routier must already know `--release`, so deploy that version for the
current release first.
Non-root SSH users need `doas` or `sudo`. The signing public key is installed as
`/etc/apk/keys/routier.rsa.pub`; the private key stays on the build machine.

`DEPLOY_FRR=install` (or `1`) also installs the [patched FRR](#patched-frr) of
the router's Alpine release, building it first with `task frr` if `dist` lacks
it; `DEPLOY_FRR=restart` installs it and then runs `rc-service frr restart`.
Without `restart` the running daemons keep the previous build until FRR is
restarted, so installing ahead of a maintenance window is possible. A restart
resets every BGP session and the EVPN state of the router, which is why it is
never implied.

```bash
task deploy HOST=root@router VERSION=0.5.4 RELEASE=2 DEPLOY_FRR=restart
```

The FRR packages and their signed index become a local repository in
`/var/lib/routier-packages/<arch>/`, listed in `/etc/apk/repositories`, and
`apk upgrade` moves the installed FRR packages (`frr` and those of
`frr-openrc`, `frr-pythontools`, `frr-rpki`, `frr-snmp` already installed) to
it. The world keeps plain names (deployment also drops `frr><Q1...` and
`routier*><Q1...` checksum pins), the packages verify with the routier key,
and because the build stays available from a repository, neither `apk upgrade`
nor `apk upgrade --available` puts Alpine's lower `-r0` back. When Alpine
publishes a higher FRR, `apk upgrade` installs it like any update; a router
that already runs a newer FRR than the build is left alone. A router that
follows a routier channel receives the same build from the repository, so
remove the `/var/lib/routier-packages` line and directory there, and anywhere
once no router needs the build.

Use a new `VERSION` or increment `RELEASE` for each deployment. An already
installed version is rejected to avoid silently skipping a rebuilt package.
Existing package hooks handle the UI restart; deployment does not explicitly
reapply network configuration or reboot the host. Uploaded files are removed
on success and retained with a diagnostic path on failure.

Run `task test-deploy` to check the deployment scripts without contacting a host.
