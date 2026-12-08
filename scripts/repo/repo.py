#!/usr/bin/env python3
import datetime
import html
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile
from urllib.parse import urlsplit

USAGE = 'unknown command or wrong arguments, run scripts/repo.sh without arguments for the usage'

CHANNELS = ('nightly', 'stable')
ARCHES = ('x86_64', 'aarch64')
FLAVORS = ('installer', 'installer-virt', 'lts', 'virt', 'stable')
KEY = Path('/key/routier.rsa')
PACKAGES = ('routier', 'routier-openrc')
KERNEL_PACKAGES = 'routier-kernel-*'
SIDE_INDEXES = 'frr-*.APKINDEX.tar.gz'
LEGACY_RELEASE = '3.23'
BRANCH = re.compile(r'^v\d+\.\d+$')
BUILD = re.compile(r'^routier(?:-openrc|-kernel-.+)?-(\d[^-]*-r\d+)\.apk$')
BROWSE = Path('/browse.html')
SITE_KEEP = ('repo',)
SETUP_STYLE = ('  .setup { padding: 16px; margin-bottom: 24px; }\n'
               '  .setup p { margin: 0 0 12px; }\n'
               '  .setup pre { margin: 0; padding: 12px 14px; overflow-x: auto; background: var(--code); border-radius: 7px; line-height: 1.6; }\n')


class Failure(Exception):
    pass


class Entry:
    def __init__(self, stamp, size, name):
        self.stamp = stamp
        self.size = size
        self.name = name


class Stage:
    def __init__(self, spec, arch):
        self.branch, self.channel = parse_channel(spec)
        self.arch = arch
        self.name = f'{spec}/{arch}'
        self.remote_dir = channel_dir(self.branch, self.channel, arch)
        self.mirrors = [channel_dir(None, self.channel, arch)] if self.branch == f'v{LEGACY_RELEASE}' else []
        self.dir = Path(tempfile.mkdtemp())
        self.remote = apks(self.remote_dir)
        seed = self.remote or next((apks(m) for m in self.mirrors if apks(m)), [])
        if not seed:
            print(f'starting the {self.name} channel')

        for package in seed:
            shutil.copy2(package, self.dir / package.name)

    def packages(self):
        return sorted(self.dir.glob('*.apk'))

    def prune(self, keep=()):
        stale = set(expired(self.remote, keep_days(self.channel)))
        stale.update(surplus(self.packages(), keep_builds(self.channel)))
        stale.difference_update(keep)
        for name in sorted(stale):
            (self.dir / name).unlink(missing_ok=True)
            print(f'pruned {name}')

    def index(self):
        index = self.dir / 'APKINDEX.tar.gz'
        index.unlink(missing_ok=True)
        packages = [p.name for p in self.packages()]
        if not packages:
            raise Failure('no packages left in the channel, nothing was published')

        result = subprocess.run(['apk', 'index', '--rewrite-arch', self.arch, '-o', index.name, *packages],
                                cwd=self.dir, capture_output=True, text=True)
        if result.returncode != 0:
            sys.stderr.write(result.stderr)
            raise Failure('apk index failed, nothing was published')

        sys.stderr.write(index_warnings(result.stderr))
        described = run('tar', '-Oxzf', str(index), 'APKINDEX').splitlines()
        got = sum(1 for line in described if line.startswith('P:'))
        if got != len(packages):
            raise Failure(f'index describes {got} of {len(packages)} packages, nothing was published')

        run('abuild-sign', '-q', str(index))
        if '.SIGN.RSA.routier.rsa.pub' not in run('tar', '-tzf', str(index)).splitlines():
            raise Failure('index signature missing, nothing was published')

    def push(self):
        publish(KEY.with_suffix('.rsa.pub'), target() / 'routier.rsa.pub')
        for remote_dir in [self.remote_dir, *self.mirrors]:
            self.push_to(remote_dir)

        write_pages()
        shutil.rmtree(self.dir)

    def push_to(self, remote_dir):
        remote_dir.mkdir(parents=True, exist_ok=True)
        for package in self.packages():
            if not (remote_dir / package.name).exists():
                publish(package, remote_dir / package.name)

        publish(self.dir / 'APKINDEX.tar.gz', remote_dir / 'APKINDEX.tar.gz')
        for package in apks(remote_dir):
            if not (self.dir / package.name).exists():
                package.unlink(missing_ok=True)


def parse_channel(spec):
    branch, _, channel = spec.rpartition('/')
    if channel not in CHANNELS:
        raise Failure('channel must be nightly or stable, optionally prefixed by an Alpine branch (v3.24/nightly)')

    if branch and not BRANCH.match(branch):
        raise Failure(f'invalid Alpine branch {branch}, expected vX.Y')

    return branch or None, channel


def channel_dir(branch, channel, arch):
    return target() / branch / channel / arch if branch else target() / channel / arch


def apks(directory):
    return sorted(directory.glob('*.apk')) if directory.is_dir() else []


def build_files(directory, build):
    names = [f'{package}-{build}.apk' for package in PACKAGES]
    kernels = sorted(p.name for p in directory.glob(f'{KERNEL_PACKAGES}-{build}.apk'))
    return names + kernels


def index_files(text):
    names = []
    package = None
    for line in text.splitlines():
        if not line:
            package = None
        elif line.startswith('P:'):
            package = line[2:]
        elif line.startswith('V:') and package:
            names.append(f'{package}-{line[2:]}.apk')

    return names


def side_files(directory):
    names = []
    for index in sorted(directory.glob(SIDE_INDEXES)):
        names.extend(index_files(run('tar', '-Oxzf', str(index), 'APKINDEX')))

    return names


def target():
    return Path(os.environ.get('TARGET', '/target'))


def images():
    return Path(os.environ.get('IMAGES', '/images'))


def run(*args):
    result = subprocess.run(args, capture_output=True, text=True)
    if result.returncode != 0:
        sys.stderr.write(result.stderr)
        raise Failure(f'{args[0]} failed')

    return result.stdout


def publish(source, dest):
    dest.parent.mkdir(parents=True, exist_ok=True)
    partial = dest.with_name(f'.{dest.name}.partial')
    shutil.copyfile(source, partial)
    partial.chmod(0o644)
    os.replace(partial, dest)


def publish_text(text, dest):
    dest.parent.mkdir(parents=True, exist_ok=True)
    partial = dest.with_name(f'.{dest.name}.partial')
    partial.write_text(text)
    partial.chmod(0o644)
    os.replace(partial, dest)


def stamp(path):
    moment = datetime.datetime.fromtimestamp(path.stat().st_mtime, datetime.timezone.utc)
    return moment.strftime('%Y/%m/%d %H:%M:%S')


def listing(root):
    entries = []
    for path in sorted(root.rglob('*')):
        relative = path.relative_to(root)
        if path.is_file() and not any(part.startswith('.') for part in relative.parts):
            entries.append(Entry(stamp(path), path.stat().st_size, relative.as_posix()))

    return entries


def keep_days(channel):
    if os.environ.get('KEEP_DAYS'):
        return int(os.environ['KEEP_DAYS'])

    return 30 if channel == 'nightly' else 0


def keep_builds(channel):
    if channel != 'nightly':
        return 0

    return int(os.environ.get('NIGHTLY_KEEP') or 3)


def expired(packages, days):
    if days <= 0:
        return []

    cutoff = datetime.datetime.now(datetime.timezone.utc).timestamp() - days * 86400
    return [p.name for p in packages if p.stat().st_mtime < cutoff]


def newest_first(builds):
    return sorted(builds.items(), key=lambda item: max((p.stat().st_mtime, p.name) for p in item[1]), reverse=True)


def surplus(packages, keep):
    if keep <= 0:
        return []

    builds = {}
    for package in packages:
        match = BUILD.match(package.name)
        if match:
            builds.setdefault(match.group(1), []).append(package)

    return [p.name for _, files in newest_first(builds)[keep:] for p in files]


def index_warnings(stderr):
    kept = []
    in_provider = False
    for line in stderr.splitlines(keepends=True):
        if line.startswith('WARNING: No provider'):
            in_provider = True
            continue

        if in_provider and line[:1].isspace():
            continue

        in_provider = False
        if line.startswith('WARNING: Total of') and 'unsatisfiable' in line:
            continue

        if 'Your repository may be broken' in line:
            continue

        kept.append(line)

    return ''.join(kept)


def install_key():
    if not KEY.is_file():
        raise Failure('signing key missing, set SIGN_KEY')

    abuild = Path('/root/.abuild')
    abuild.mkdir(parents=True, exist_ok=True)
    shutil.copy(KEY, abuild / 'routier.rsa')
    (abuild / 'routier.rsa').chmod(0o600)
    shutil.copy(KEY.with_suffix('.rsa.pub'), abuild / 'routier.rsa.pub')
    (abuild / 'abuild.conf').write_text(f'PACKAGER_PRIVKEY="{abuild}/routier.rsa"\n')
    shutil.copy(KEY.with_suffix('.rsa.pub'), '/etc/apk/keys/routier.rsa.pub')


def human(size):
    for unit, scale in (('GiB', 1 << 30), ('MiB', 1 << 20), ('KiB', 1 << 10)):
        if size >= scale:
            return f'{size / scale:.1f} {unit}'

    return f'{size} B'


def row(kind, href, label, size='', date=''):
    icon = 'up' if href == '..' else 'folder' if kind == 'dir' else 'file'
    return (f'      <a class="row {kind}" href="{html.escape(href)}">\n'
            f'        <svg class="icon"><use href="#i-{icon}"/></svg>\n'
            f'        <span class="name">{html.escape(label)}</span>\n'
            f'        <span class="meta size">{size}</span>\n'
            f'        <span class="meta date">{date}</span>\n'
            '      </a>\n')


def setup_note(repo, site):
    repo, site = html.escape(repo), html.escape(site)
    return ('    <div class="boxed-list setup">\n'
            f'      <p>Add the repository to an Alpine or Routier host, then <code>apk add routier</code>. '
            f'Documentation: <a href="{site}">{site}</a>.</p>\n'
            f'      <pre>wget -qO /etc/apk/keys/routier.rsa.pub {repo}/routier.rsa.pub\n'
            f'echo {repo}/v$(cut -d. -f1,2 /etc/alpine-release)/nightly &gt;&gt; /etc/apk/repositories</pre>\n'
            '    </div>\n')


def page_head(template, title):
    lines = []
    for line in template.splitlines(keepends=True):
        if line.startswith('</style>'):
            lines.append(SETUP_STYLE)

        lines.append(line.replace('{{html .Name}}', html.escape(title)))
        if '<span class="wordmark">' in line:
            break

    return ''.join(lines) + '    </div>\n'


def tree_entries(entries):
    kept = [e for e in entries if not e.name.startswith('state/') and e.name.split('/')[-1] != 'index.html']
    return sorted(kept, key=lambda e: e.name)


def render_pages(entries, template, repo, site):
    base = urlsplit(repo).path.rstrip('/')
    subdirs = {'': []}
    files = {'': []}
    for entry in entries:
        parts = entry.name.split('/')
        path = ''
        for part in parts[:-1]:
            child = f'{path}{part}/'
            if child not in subdirs:
                subdirs[child] = []
                files[child] = []
                subdirs[path].append(part)

            path = child

        files[path].append((parts[-1], entry))

    pages = {}
    for path in subdirs:
        rows = [row('dir', '..', 'Parent directory')] if path else []
        rows += [row('dir', f'{base}/{path}{name}/', name) for name in subdirs[path]]
        rows += [row('file', f'{base}/{entry.name}', name, human(entry.size), entry.stamp[:16].replace('/', '-'))
                 for name, entry in files[path]]
        title = f'Routier packages – /{path}' if path else 'Routier packages'
        heading = f'/{path}' if path else 'Packages'
        pages[path] = (page_head(template, title)
                       + (breadcrumbs(base, path) if path else '')
                       + '  </header>\n\n  <main>\n'
                       + f'    <h1>{html.escape(heading)}</h1>\n'
                       + f'    <p class="summary">{len(subdirs[path])} directories, {len(files[path])} files</p>\n'
                       + ('' if path else setup_note(repo, site))
                       + '    <div class="boxed-list">\n' + ''.join(rows) + '    </div>\n'
                       + '  </main>\n</body>\n</html>\n')

    return pages


def breadcrumbs(base, path):
    links = [f'      <a href="{html.escape(base)}/">Home</a>\n']
    link = f'{base}/'
    for segment in path.rstrip('/').split('/'):
        link = f'{link}{segment}/'
        links.append(f'      <a href="{html.escape(link)}">{html.escape(segment)}</a>\n')

    return '    <nav class="breadcrumbs">\n' + ''.join(links) + '    </nav>\n'


def write_pages():
    entries = tree_entries(listing(target()))
    pages = render_pages(entries, BROWSE.read_text(), os.environ['REPO_URL'], os.environ['SITE_URL'])
    for path, body in pages.items():
        publish_text(body, target() / path / 'index.html')


def mirror(source, dest, keep=()):
    wanted = set()
    for path in sorted(source.rglob('*')):
        relative = path.relative_to(source)
        if relative.parts[0] in keep:
            raise Failure(f'{relative} would overwrite the reserved {relative.parts[0]}/ tree')

        wanted.add(relative)
        if path.is_dir():
            (dest / relative).mkdir(parents=True, exist_ok=True)
        else:
            publish(path, dest / relative)

    for path in sorted(dest.rglob('*'), reverse=True):
        relative = path.relative_to(dest)
        if relative.parts[0] in keep or relative in wanted:
            continue

        if not path.is_dir():
            path.unlink()
        elif not any(path.iterdir()):
            path.rmdir()


def check_arch(arch):
    if arch not in ARCHES:
        raise Failure(f'unsupported arch {arch}')


def cmd_add(channel, arch, version, release):
    parse_channel(channel)
    check_arch(arch)
    install_key()
    stage = Stage(channel, arch)
    for name in build_files(Path('/pkgs'), f'{version}-r{release}'):
        source = Path('/pkgs') / name
        if not source.is_file():
            raise Failure(f'missing {name} in the dist directory of {stage.name}')

        shutil.copy(source, stage.dir / name)

    sides = side_files(Path('/pkgs'))
    add_side_packages(stage, Path('/pkgs'), sides)
    stage.prune(keep=sides)
    stage.index()
    stage.push()
    print(f'published routier {version}-r{release} to {stage.name}')


def add_side_packages(stage, source_dir, names):
    for name in names:
        source = source_dir / name
        if not source.is_file():
            raise Failure(f'missing {name} in the dist directory of {stage.name}')

        if (stage.dir / name).exists():
            print(f'kept the published {name}')
        else:
            shutil.copy(source, stage.dir / name)
            print(f'added {name}')


def cmd_remove(channel, arch, build):
    parse_channel(channel)
    check_arch(arch)
    install_key()
    stage = Stage(channel, arch)
    found = False
    for name in build_files(stage.dir, build):
        path = stage.dir / name
        if path.exists():
            path.unlink()
            found = True

    if not found:
        raise Failure(f'routier {build} is not in {stage.name}')

    stage.index()
    stage.push()
    print(f'removed routier {build} from {stage.name}')


def cmd_promote(arch, build, branch=None):
    check_arch(arch)
    prefix = f'{branch}/' if branch else ''
    install_key()
    stage = Stage(f'{prefix}stable', arch)
    nightly = channel_dir(stage.branch, 'nightly', arch)
    for name in build_files(nightly, build):
        source = nightly / name
        if not source.is_file():
            raise Failure(f'routier {build} is not in {prefix}nightly/{arch}')

        shutil.copy(source, stage.dir / source.name)

    stage.index()
    stage.push()
    print(f'promoted routier {build} to {stage.name}')


def cmd_prune(channel, arch):
    parse_channel(channel)
    check_arch(arch)
    install_key()
    stage = Stage(channel, arch)
    stage.prune()
    stage.index()
    stage.push()


def cmd_reindex(channel, arch):
    parse_channel(channel)
    check_arch(arch)
    install_key()
    stage = Stage(channel, arch)
    stage.index()
    stage.push()
    print(f'reindexed {stage.name}')


def cmd_list():
    for entry in listing(target()):
        if entry.name.endswith(('.apk', '.iso', '.qcow2')):
            print(f'{entry.stamp} {entry.size:>12} {entry.name}')


def iso_names(arch, flavor, channel='stable'):
    image = 'routier' if flavor == 'lts' else f'routier-{flavor}'
    prefix = 'routier-latest-nightly' if channel == 'nightly' else 'routier-latest'
    latest = f'{prefix}-{arch}.iso' if flavor == 'installer' else f'{prefix}-{flavor}-{arch}.iso'
    return f'{image}-[0-9]*-{arch}.iso', latest


def image_keep():
    return int(os.environ.get('ISO_KEEP') or 5)


def publish_image(kind, pattern, latest, subdir='', keep=None):
    built = sorted((images() / kind).glob(pattern), key=lambda p: p.stat().st_mtime, reverse=True)
    if not built:
        raise Failure(f'no dist/{kind} image matching {pattern}')

    name = built[0].name
    image_dir = target() / kind / subdir if subdir else target() / kind
    publish(built[0], image_dir / name)
    publish(image_dir / name, image_dir / latest)
    published = sorted(image_dir.glob(pattern), key=lambda p: p.stat().st_mtime, reverse=True)
    for old in published[keep or image_keep():]:
        old.unlink()
        print(f'pruned {old.name}')

    write_pages()
    print(f'published {name} as {latest}')


def cmd_iso(arch, flavor='installer', channel='stable'):
    check_arch(arch)
    if flavor not in FLAVORS:
        raise Failure(f'unsupported flavor {flavor}')

    if channel not in CHANNELS:
        raise Failure(f'unsupported image channel {channel}, expected nightly or stable')

    if channel == 'nightly':
        publish_image('iso', *iso_names(arch, flavor, channel), subdir='nightly', keep=1)
    else:
        publish_image('iso', *iso_names(arch, flavor))


def cmd_cloud(arch):
    check_arch(arch)
    publish_image('cloud', f'routier-cloud-[0-9]*-{arch}.qcow2', f'routier-latest-cloud-{arch}.qcow2')


def cmd_page():
    write_pages()
    print(f'rewrote the listing pages of {target()}')


def cmd_site():
    if not Path('/site/index.html').is_file():
        raise Failure('website/build is empty, build the site first')

    mirror(Path('/site'), target(), SITE_KEEP)
    print('published the website')


def cmd_counter(action, arch, version, release=None):
    state = target() / 'state' / 'releases' / arch / version
    if action == 'next' and release is None:
        last = state.read_text().strip() if state.is_file() else ''
        print(int(last) + 1 if last else 0)
    elif action == 'set' and release is not None:
        publish_text(f'{int(release)}\n', state)
    else:
        raise Failure(USAGE)


COMMANDS = {
    'add': (cmd_add, 4, 4),
    'remove': (cmd_remove, 3, 3),
    'promote': (cmd_promote, 2, 3),
    'prune': (cmd_prune, 2, 2),
    'reindex': (cmd_reindex, 2, 2),
    'list': (cmd_list, 0, 0),
    'iso': (cmd_iso, 1, 3),
    'cloud': (cmd_cloud, 1, 1),
    'counter': (cmd_counter, 3, 4),
    'site': (cmd_site, 0, 0),
    'page': (cmd_page, 0, 0),
}


def main(args):
    if not args or args[0] not in COMMANDS:
        raise Failure(USAGE)

    handler, least, most = COMMANDS[args[0]]
    if not least <= len(args) - 1 <= most:
        raise Failure(USAGE)

    handler(*args[1:])


if __name__ == '__main__':
    try:
        main(sys.argv[1:])
    except Failure as failure:
        print(failure, file=sys.stderr)
        sys.exit(1)
