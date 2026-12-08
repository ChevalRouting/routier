#!/usr/bin/env python3
import io
import os
from pathlib import Path
import tarfile
import tempfile
import time
import unittest

import repo

TEMPLATE = (Path(__file__).resolve().parents[2] / 'assets' / 'browse-routier.html').read_text()
FILES = {
    'routier.rsa.pub': 800,
    'iso/routier-installer-0.0.5-r500-x86_64.iso': 3000,
    'index.html': 10,
    'nightly/index.html': 10,
    'nightly/x86_64/APKINDEX.tar.gz': 2048,
    'nightly/x86_64/routier-0.0.5-r500.apk': 5242880,
    'nightly/x86_64/.routier-0.0.5-r501.apk.partial': 1,
    'state/releases/x86_64/0.0.5': 2,
}
MTIME = 1795430460
FRR_INDEX = ('C:Q1abc=\nP:frr\nV:10.6.1-r3\nA:x86_64\n\n'
             'C:Q1def=\nP:frr-pythontools\nV:10.6.1-r3\nA:x86_64\n\n'
             'C:Q1ghi=\nP:frr-openrc\nV:10.6.1-r3\nA:x86_64\n')


def write_index(path, text):
    data = text.encode()
    with tarfile.open(path, 'w:gz') as archive:
        member = tarfile.TarInfo('APKINDEX')
        member.size = len(data)
        archive.addfile(member, io.BytesIO(data))


def make_tree(root, files):
    for name, size in files.items():
        path = root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        with open(path, 'wb') as f:
            f.truncate(size)
        os.utime(path, (MTIME, MTIME))


class TreeTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        make_tree(self.root, FILES)

    def tearDown(self):
        self.tmp.cleanup()

    def pages(self, repo_url='https://routier.chevalrouting.org/repo'):
        entries = repo.tree_entries(repo.listing(self.root))
        return repo.render_pages(entries, TEMPLATE, repo_url, 'https://routier.chevalrouting.org')

    def test_listing_skips_hidden_files(self):
        names = [e.name for e in repo.listing(self.root)]
        self.assertIn('nightly/x86_64/routier-0.0.5-r500.apk', names)
        self.assertNotIn('nightly/x86_64/.routier-0.0.5-r501.apk.partial', names)
        entry = next(e for e in repo.listing(self.root) if e.name == 'routier.rsa.pub')
        self.assertEqual(entry.size, 800)
        self.assertEqual(entry.stamp, '2026/11/23 10:41:00')

    def test_tree_drops_state_and_pages(self):
        names = [e.name for e in repo.tree_entries(repo.listing(self.root))]
        self.assertNotIn('index.html', names)
        self.assertNotIn('nightly/index.html', names)
        self.assertFalse(any(n.startswith('state/') for n in names))
        self.assertEqual(names, sorted(names))

    def test_every_directory_has_a_page(self):
        self.assertEqual(sorted(self.pages()), ['', 'iso/', 'nightly/', 'nightly/x86_64/'])

    def test_links_stay_under_the_repository_path(self):
        root = self.pages()['']
        self.assertIn('href="/repo/iso/"', root)
        self.assertIn('href="/repo/nightly/"', root)
        self.assertIn('href="/repo/routier.rsa.pub"', root)
        self.assertNotIn('href="/iso/"', root)
        leaf = self.pages()['nightly/x86_64/']
        self.assertIn('href="/repo/nightly/x86_64/routier-0.0.5-r500.apk"', leaf)
        self.assertIn('<a href="/repo/">Home</a>', leaf)
        self.assertIn('<a href="/repo/nightly/">nightly</a>', leaf)
        self.assertIn('<a href="/repo/nightly/x86_64/">x86_64</a>', leaf)

    def test_root_page_has_setup_and_counts(self):
        root = self.pages()['']
        self.assertIn('echo https://routier.chevalrouting.org/repo/v$(cut -d. -f1,2 /etc/alpine-release)/nightly &gt;&gt; /etc/apk/repositories', root)
        self.assertIn('2 directories, 1 files', root)
        self.assertIn('<title>Routier packages</title>', root)
        self.assertIn('.setup pre', root)
        self.assertNotIn('Parent directory', root)
        self.assertTrue(root.endswith('</html>\n'))

    def test_file_rows_show_size_and_date(self):
        leaf = self.pages()['nightly/x86_64/']
        self.assertIn('5.0 MiB', leaf)
        self.assertIn('2026-11-23 10:41', leaf)
        self.assertIn('Parent directory', leaf)
        self.assertIn('<title>Routier packages – /nightly/x86_64/</title>', leaf)

    def test_repository_at_the_domain_root(self):
        self.assertIn('href="/iso/"', self.pages('https://repo.example.org')[''])

    def test_counter(self):
        os.environ['TARGET'] = str(self.root)
        try:
            repo.cmd_counter('set', 'aarch64', '0.0.6', '4')
            self.assertEqual((self.root / 'state/releases/aarch64/0.0.6').read_text(), '4\n')
        finally:
            del os.environ['TARGET']


class MirrorTest(unittest.TestCase):
    def test_mirror_replaces_the_site_and_keeps_the_repository(self):
        with tempfile.TemporaryDirectory() as tmp:
            source, dest = Path(tmp) / 'build', Path(tmp) / 'public'
            make_tree(source, {'index.html': 5, 'docs/intro/index.html': 5})
            make_tree(dest, {'index.html': 1, 'old/page.html': 1, 'repo/routier.rsa.pub': 800})
            repo.mirror(source, dest, repo.SITE_KEEP)
            names = sorted(p.relative_to(dest).as_posix() for p in dest.rglob('*') if p.is_file())
            self.assertEqual(names, ['docs/intro/index.html', 'index.html', 'repo/routier.rsa.pub'])
            self.assertFalse((dest / 'old').exists())
            self.assertEqual((dest / 'index.html').stat().st_size, 5)

    def test_mirror_refuses_to_overwrite_the_repository(self):
        with tempfile.TemporaryDirectory() as tmp:
            source, dest = Path(tmp) / 'build', Path(tmp) / 'public'
            make_tree(source, {'repo/index.html': 5})
            dest.mkdir()
            with self.assertRaises(repo.Failure):
                repo.mirror(source, dest, repo.SITE_KEEP)


class HelpersTest(unittest.TestCase):
    def test_human(self):
        self.assertEqual(repo.human(512), '512 B')
        self.assertEqual(repo.human(2048), '2.0 KiB')
        self.assertEqual(repo.human(3 << 30), '3.0 GiB')

    def test_index_warnings_drop_known_noise(self):
        stderr = ('WARNING: No provider for dependency foo\n'
                  '  required by: routier\n'
                  'WARNING: Total of 1 unsatisfiable package names. Your repository may be broken.\n'
                  'something else\n')
        self.assertEqual(repo.index_warnings(stderr), 'something else\n')

    def test_iso_names(self):
        self.assertEqual(repo.iso_names('x86_64', 'installer'),
                         ('routier-installer-[0-9]*-x86_64.iso', 'routier-latest-x86_64.iso'))
        self.assertEqual(repo.iso_names('aarch64', 'installer-virt'),
                         ('routier-installer-virt-[0-9]*-aarch64.iso', 'routier-latest-installer-virt-aarch64.iso'))
        self.assertEqual(repo.iso_names('x86_64', 'lts')[0], 'routier-[0-9]*-x86_64.iso')

    def test_cloud_and_iso_images_publish_with_latest_names(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            make_tree(root / 'images', {'cloud/routier-cloud-0.0.5-r502-x86_64.qcow2': 7,
                                        'iso/routier-installer-virt-0.0.5-r502-x86_64.iso': 5})
            env = {'TARGET': str(root / 'public'), 'IMAGES': str(root / 'images'),
                   'REPO_URL': 'https://x.org/repo', 'SITE_URL': 'https://x.org'}
            os.environ.update(env)
            browse = repo.BROWSE
            repo.BROWSE = Path(__file__).resolve().parents[2] / 'assets' / 'browse-routier.html'
            try:
                repo.cmd_cloud('x86_64')
                repo.cmd_iso('x86_64', 'installer-virt')
            finally:
                repo.BROWSE = browse
                for key in env:
                    del os.environ[key]
            names = sorted(p.relative_to(root / 'public').as_posix() for p in (root / 'public').rglob('*.*'))
            self.assertIn('cloud/routier-latest-cloud-x86_64.qcow2', names)
            self.assertIn('iso/routier-latest-installer-virt-x86_64.iso', names)
            self.assertIn('cloud/index.html', names)

    def test_iso_flavors_do_not_overlap(self):
        names = ['routier-installer-0.0.5-r502-x86_64.iso', 'routier-installer-virt-0.0.5-r502-x86_64.iso']
        for flavor, expected in (('installer', names[0]), ('installer-virt', names[1])):
            pattern = repo.iso_names('x86_64', flavor)[0]
            self.assertEqual([n for n in names if Path(n).match(pattern)], [expected])

    def test_keep_days(self):
        self.assertEqual(repo.keep_days('nightly'), 30)
        self.assertEqual(repo.keep_days('stable'), 0)

    def test_keep_builds(self):
        self.assertEqual(repo.keep_builds('nightly'), 3)
        self.assertEqual(repo.keep_builds('stable'), 0)
        os.environ['NIGHTLY_KEEP'] = '5'
        try:
            self.assertEqual(repo.keep_builds('nightly'), 5)
            self.assertEqual(repo.keep_builds('stable'), 0)
        finally:
            del os.environ['NIGHTLY_KEEP']

    def test_nightly_iso_names(self):
        self.assertEqual(repo.iso_names('x86_64', 'installer', 'nightly'),
                         ('routier-installer-[0-9]*-x86_64.iso', 'routier-latest-nightly-x86_64.iso'))
        self.assertEqual(repo.iso_names('aarch64', 'installer-virt', 'nightly')[1],
                         'routier-latest-nightly-installer-virt-aarch64.iso')

    def test_nightly_iso_keeps_only_the_latest_and_spares_stable(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            make_tree(root / 'public', {'iso/routier-installer-1.0.0-r0-x86_64.iso': 3,
                                        'iso/routier-latest-x86_64.iso': 3,
                                        'iso/nightly/routier-installer-1.0.0-r4-x86_64.iso': 4,
                                        'iso/nightly/routier-latest-nightly-x86_64.iso': 4})
            make_tree(root / 'images', {'iso/routier-installer-1.0.0-r5-x86_64.iso': 5})
            env = {'TARGET': str(root / 'public'), 'IMAGES': str(root / 'images'),
                   'REPO_URL': 'https://x.org/repo', 'SITE_URL': 'https://x.org', 'ISO_KEEP': '1'}
            os.environ.update(env)
            browse = repo.BROWSE
            repo.BROWSE = Path(__file__).resolve().parents[2] / 'assets' / 'browse-routier.html'
            try:
                repo.cmd_iso('x86_64', 'installer', 'nightly')
                with self.assertRaises(repo.Failure):
                    repo.cmd_iso('x86_64', 'installer', 'beta')
            finally:
                repo.BROWSE = browse
                for key in env:
                    del os.environ[key]
            names = sorted(p.relative_to(root / 'public').as_posix() for p in (root / 'public').rglob('*.iso'))
            self.assertEqual(names, ['iso/nightly/routier-installer-1.0.0-r5-x86_64.iso',
                                     'iso/nightly/routier-latest-nightly-x86_64.iso',
                                     'iso/routier-installer-1.0.0-r0-x86_64.iso',
                                     'iso/routier-latest-x86_64.iso'])
            self.assertEqual((root / 'public/iso/nightly/routier-latest-nightly-x86_64.iso').stat().st_size, 5)

    def test_surplus_keeps_the_newest_builds(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            files = {}
            for release in range(1, 6):
                files.update({f'routier-1.0.0-r{release}.apk': 1, f'routier-openrc-1.0.0-r{release}.apk': 1,
                              f'routier-kernel-lts-1.0.0-r{release}.apk': 1})
            files['frr-10.6.1-r0.apk'] = 1
            make_tree(root, files)
            for release in range(1, 6):
                for name in (f'routier-1.0.0-r{release}.apk', f'routier-openrc-1.0.0-r{release}.apk',
                             f'routier-kernel-lts-1.0.0-r{release}.apk'):
                    os.utime(root / name, (MTIME + release, MTIME + release))
            packages = sorted(root.glob('*.apk'))
            self.assertEqual(sorted(repo.surplus(packages, 3)),
                             ['routier-1.0.0-r1.apk', 'routier-1.0.0-r2.apk',
                              'routier-kernel-lts-1.0.0-r1.apk', 'routier-kernel-lts-1.0.0-r2.apk',
                              'routier-openrc-1.0.0-r1.apk', 'routier-openrc-1.0.0-r2.apk'])
            self.assertEqual(repo.surplus(packages, 0), [])
            self.assertEqual(repo.surplus(packages, 5), [])


class ChannelTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.saved = (os.environ.get('TARGET'), repo.KEY, repo.BROWSE, os.environ.get('REPO_URL'), os.environ.get('SITE_URL'))
        os.environ.update(TARGET=str(self.root / 'target'), REPO_URL='https://r.example/repo', SITE_URL='https://r.example')
        key = self.root / 'key' / 'routier.rsa'
        key.parent.mkdir()
        key.write_text('private')
        key.with_suffix('.rsa.pub').write_text('public')
        repo.KEY = key
        browse = self.root / 'browse.html'
        browse.write_text(TEMPLATE)
        repo.BROWSE = browse

    def tearDown(self):
        target, repo.KEY, repo.BROWSE, repo_url, site_url = self.saved
        for name, value in (('TARGET', target), ('REPO_URL', repo_url), ('SITE_URL', site_url)):
            if value is None:
                os.environ.pop(name, None)
            else:
                os.environ[name] = value
        self.tmp.cleanup()

    def test_parse_channel(self):
        self.assertEqual(repo.parse_channel('nightly'), (None, 'nightly'))
        self.assertEqual(repo.parse_channel('v3.24/stable'), ('v3.24', 'stable'))
        for bad in ['beta', 'v3.24/beta', '3.24/nightly', 'v3/nightly', 'a/v3.24/nightly']:
            with self.assertRaises(repo.Failure):
                repo.parse_channel(bad)

    def test_channel_dirs(self):
        target = self.root / 'target'
        self.assertEqual(repo.channel_dir(None, 'nightly', 'x86_64'), target / 'nightly' / 'x86_64')
        self.assertEqual(repo.channel_dir('v3.24', 'nightly', 'x86_64'), target / 'v3.24' / 'nightly' / 'x86_64')

    def test_build_files_include_kernel_packages(self):
        make_tree(self.root / 'pkgs', {'routier-kernel-stable-0.5-r1.apk': 1, 'routier-kernel-lts-0.5-r1.apk': 1,
                                       'routier-kernel-lts-0.5-r2.apk': 1})
        self.assertEqual(repo.build_files(self.root / 'pkgs', '0.5-r1'),
                         ['routier-0.5-r1.apk', 'routier-openrc-0.5-r1.apk',
                          'routier-kernel-lts-0.5-r1.apk', 'routier-kernel-stable-0.5-r1.apk'])

    def push(self, spec, name):
        stage = repo.Stage(spec, 'x86_64')
        (stage.dir / name).write_text('apk')
        (stage.dir / 'APKINDEX.tar.gz').write_text('index')
        stage.push()
        return stage

    def test_nightly_prune_keeps_the_last_builds(self):
        old = {f'v3.24/nightly/x86_64/routier-1.0.0-r{r}.apk': 1 for r in range(1, 4)}
        make_tree(self.root / 'target', old)
        for r, name in enumerate(sorted(old), start=1):
            moment = time.time() - 3600 + r
            os.utime(self.root / 'target' / name, (moment, moment))
        stage = repo.Stage('v3.24/nightly', 'x86_64')
        (stage.dir / 'routier-1.0.0-r4.apk').write_text('apk')
        stage.prune()
        self.assertEqual([p.name for p in stage.packages()],
                         ['routier-1.0.0-r2.apk', 'routier-1.0.0-r3.apk', 'routier-1.0.0-r4.apk'])

    def test_stable_prune_keeps_every_build(self):
        old = {f'v3.24/stable/x86_64/routier-1.0.{r}-r0.apk': 1 for r in range(1, 6)}
        make_tree(self.root / 'target', old)
        stage = repo.Stage('v3.24/stable', 'x86_64')
        stage.prune()
        self.assertEqual(len(stage.packages()), 5)

    def test_new_release_publishes_under_its_branch_only(self):
        self.push('v3.24/nightly', 'routier-0.5-r2.apk')
        target = self.root / 'target'
        self.assertTrue((target / 'v3.24' / 'nightly' / 'x86_64' / 'routier-0.5-r2.apk').is_file())
        self.assertFalse((target / 'nightly').exists())

    def test_legacy_release_keeps_the_unversioned_path(self):
        make_tree(self.root / 'target', {'nightly/x86_64/routier-0.5-r0.apk': 1})
        stage = self.push('v3.23/nightly', 'routier-0.5-r1.apk')
        target = self.root / 'target'
        self.assertEqual(stage.mirrors, [target / 'nightly' / 'x86_64'])
        for directory in [target / 'v3.23' / 'nightly' / 'x86_64', target / 'nightly' / 'x86_64']:
            self.assertEqual(sorted(p.name for p in directory.glob('*.apk')), ['routier-0.5-r0.apk', 'routier-0.5-r1.apk'])
            self.assertTrue((directory / 'APKINDEX.tar.gz').is_file())

    def test_side_files_list_the_packages_of_each_build_index(self):
        pkgs = self.root / 'pkgs'
        pkgs.mkdir()
        write_index(pkgs / 'frr-10.6.1-r3.APKINDEX.tar.gz', FRR_INDEX)
        write_index(pkgs / 'APKINDEX.tar.gz', 'P:routier\nV:1.0.0-r9\n')
        write_index(pkgs / 'routier-1.0.0-r9.APKINDEX.tar.gz', 'P:routier\nV:1.0.0-r9\n')
        self.assertEqual(repo.side_files(pkgs),
                         ['frr-10.6.1-r3.apk', 'frr-pythontools-10.6.1-r3.apk', 'frr-openrc-10.6.1-r3.apk'])

    def test_index_files_skip_records_without_a_name(self):
        self.assertEqual(repo.index_files('V:1-r0\n\nP:frr\n\nV:2-r0\nP:frr-snmp\nV:10.6.1-r3\n'),
                         ['frr-snmp-10.6.1-r3.apk'])

    def test_nightly_prune_spares_the_current_side_build(self):
        month_ago = time.time() - 40 * 86400
        old = {'v3.24/nightly/x86_64/frr-10.6.1-r3.apk': 1, 'v3.24/nightly/x86_64/frr-10.6.1-r2.apk': 1,
               'v3.24/nightly/x86_64/routier-1.0.0-r1.apk': 1}
        make_tree(self.root / 'target', old)
        for name in old:
            os.utime(self.root / 'target' / name, (month_ago, month_ago))
        make_tree(self.root / 'pkgs', {'frr-10.6.1-r3.apk': 1, 'routier-1.0.0-r2.apk': 1})
        stage = repo.Stage('v3.24/nightly', 'x86_64')
        repo.add_side_packages(stage, self.root / 'pkgs', ['frr-10.6.1-r3.apk'])
        (stage.dir / 'routier-1.0.0-r2.apk').write_text('apk')
        stage.prune(keep=['frr-10.6.1-r3.apk'])
        self.assertEqual([p.name for p in stage.packages()], ['frr-10.6.1-r3.apk', 'routier-1.0.0-r2.apk'])

    def test_side_packages_keep_the_published_copy(self):
        make_tree(self.root / 'target', {'v3.24/stable/x86_64/frr-10.6.1-r3.apk': 0})
        (self.root / 'target/v3.24/stable/x86_64/frr-10.6.1-r3.apk').write_text('published')
        (self.root / 'pkgs').mkdir()
        (self.root / 'pkgs/frr-10.6.1-r3.apk').write_text('rebuilt')
        (self.root / 'pkgs/frr-openrc-10.6.1-r3.apk').write_text('rebuilt')
        stage = repo.Stage('v3.24/stable', 'x86_64')
        repo.add_side_packages(stage, self.root / 'pkgs', ['frr-10.6.1-r3.apk', 'frr-openrc-10.6.1-r3.apk'])
        self.assertEqual((stage.dir / 'frr-10.6.1-r3.apk').read_text(), 'published')
        self.assertEqual((stage.dir / 'frr-openrc-10.6.1-r3.apk').read_text(), 'rebuilt')
        with self.assertRaises(repo.Failure):
            repo.add_side_packages(stage, self.root / 'pkgs', ['frr-snmp-10.6.1-r3.apk'])


if __name__ == '__main__':
    unittest.main()
