"""Offline Go package impact evaluator contracts (see docs/specs/platform)."""

import copy
import hashlib
import importlib
import io
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tarfile
import tempfile
import unittest

from git_fixture import git_fixture_env

impact = importlib.import_module('go-package-impact')

SQLITE = impact.SQLITE_PACKAGE
MODULE = 'github.com/kandev/kandev'

WORKFLOW = r'''name: Backend Tests
on: [pull_request]
jobs:
  changes:
    name: Detect relevant changes
  sdk_builder:
    name: Plugin SDK Docker builder
    if: "needs.changes.outputs.run == 'true'"
  sdk_package:
    name: Plugin SDK packed consumer
    if: "needs.changes.outputs.run == 'true'"
  static_checks:
    name: Backend Static Checks
    if: "needs.changes.outputs.run == 'true'"
  test_shards:
    name: Backend Tests (${{ matrix.shard }}/4)
    if: "needs.changes.outputs.run == 'true'"
    strategy:
      matrix:
        include:
          - {shard: 1, index: 0}
          - {shard: 2, index: 1}
          - {shard: 3, index: 2}
          - {shard: 4, index: 3}
  repository_tests:
    name: Backend Repository (${{ matrix.shard }}/3)
    if: "needs.changes.outputs.run == 'true'"
    strategy:
      matrix:
        shard: [1, 2, 3]
  test_ambient_env:
    name: Backend (ambient integration env)
    if: "needs.changes.outputs.run == 'true'"
  postgres-boot:
    name: Backend Postgres (${{ matrix.cohort }})
    if: "needs.changes.outputs.run == 'true'"
    strategy:
      matrix:
        cohort: [packages, 1, 2, 3]
  postgres-18:
    name: Backend Postgres 18
    if: "needs.changes.outputs.run == 'true'"
  test-windows:
    name: Backend (windows, ${{ matrix.label }})
    if: "needs.changes.outputs.run == 'true'"
    strategy:
      matrix:
        include:
          - {label: process 1/4}
          - {label: process 2/4}
          - {label: process 3/4}
          - {label: process 4/4}
          - {label: native}
          - {label: compile}
          - {label: persistence}
          - {label: settings}
  sidebar-resources:
    name: Sidebar resource bounds (${{ matrix.mode }})
    if: "needs.changes.outputs.sidebar_resources == 'true'"
    strategy:
      matrix:
        mode: [memory-1, memory-2, memory-3, timing]
  test:
    name: Run Backend Tests
    if: "${{ always() }}"
'''

REPOSITORY_SCRIPT = '''#!/usr/bin/env python3
PACKAGE = "github.com/kandev/kandev/internal/task/repository/sqlite"
SCALE_SKIP = "^TestDeliveryRetentionStorage(ProtectedGap)?$/SQLite$"
'''

WINDOWS_LABELS = [
    'process 1/4', 'process 2/4', 'process 3/4', 'process 4/4',
    'native', 'compile', 'persistence', 'settings',
]

JOB_NAMES = [
    'Detect relevant changes',
    'Plugin SDK Docker builder',
    'Plugin SDK packed consumer',
    'Backend Static Checks',
    *[f'Backend Tests ({n}/4)' for n in range(1, 5)],
    *[f'Backend Repository ({n}/3)' for n in range(1, 4)],
    'Backend (ambient integration env)',
    'Backend Postgres 18',
    *[f'Backend Postgres ({cohort})' for cohort in ('packages', 1, 2, 3)],
    *[f'Backend (windows, {label})' for label in WINDOWS_LABELS],
    'Sidebar resource bounds (${{ matrix.mode }})',
    'Run Backend Tests',
]


def base_module():
    """A small Go module with isolated, shared, test and variant owners."""
    files = {
        'apps/backend/go.mod': 'module github.com/kandev/kandev\n\ngo 1.26.0\n',
        'apps/backend/leaf/leaf.go': 'package leaf\n\nfunc Value() int { return 1 }\n',
        'apps/backend/leaf/helper.go': 'package leaf\n\nfunc helper() int { return 2 }\n',
        'apps/backend/leaf/extra.go': 'package leaf\n\nfunc extra() int { return 3 }\n',
        'apps/backend/consumer/consumer.go': (
            'package consumer\n\nimport "github.com/kandev/kandev/leaf"\n\n'
            'func Get() int { return leaf.Value() }\n'
        ),
        'apps/backend/internal_tester/tester.go': 'package internal_tester\n',
        'apps/backend/internal_tester/tester_test.go': (
            'package internal_tester\n\nimport (\n\t"testing"\n\t"github.com/kandev/kandev/leaf"\n)\n\n'
            'func TestInternal(t *testing.T) { _ = leaf.Value() }\n'
        ),
        'apps/backend/external_tester/tester.go': 'package external_tester\n',
        'apps/backend/external_tester/tester_test.go': (
            'package external_tester_test\n\nimport (\n\t"testing"\n\t"github.com/kandev/kandev/leaf"\n)\n\n'
            'func TestExternal(t *testing.T) { _ = leaf.Value() }\n'
        ),
        'apps/backend/unrelated/unrelated.go': 'package unrelated\n\nfunc Other() int { return 4 }\n',
        'apps/backend/assetpkg/asset.go': (
            'package assetpkg\n\nimport _ "embed"\n\n//go:embed data.txt\nvar Data string\n'
        ),
        'apps/backend/assetpkg/data.txt': 'asset\n',
        'apps/backend/asset_user/user.go': (
            'package asset_user\n\nimport "github.com/kandev/kandev/assetpkg"\n\n'
            'func Len() int { return len(assetpkg.Data) }\n'
        ),
        'apps/backend/racepkg/race_only.go': '//go:build race\n\npackage racepkg\n\nvar R int\n',
        'apps/backend/winconsumer/win_only_windows.go': (
            '//go:build windows\n\npackage winconsumer\n\nimport "github.com/kandev/kandev/leaf"\n\n'
            'var _ = leaf.Value\n'
        ),
        'apps/backend/windowsraceconsumer/consumer_windows.go': (
            '//go:build windows && race && !fts5\n\npackage windowsraceconsumer\n\n'
            'import "github.com/kandev/kandev/leaf"\n\nvar _ = leaf.Value\n'
        ),
        'apps/backend/ftspkg/fts_only.go': '//go:build fts5\n\npackage ftspkg\n\nvar F int\n',
        'apps/backend/taggedpkg/sqlite_only.go': (
            '//go:build sqlite_fts5\n\npackage taggedpkg\n\nvar S int\n'
        ),
        'apps/backend/internal/task/repository/sqlite/repository.go': 'package sqlite\n',
    }
    return files


def write_path(path, content):
    path.parent.mkdir(parents=True, exist_ok=True)
    if content is None:
        if path.exists() or path.is_symlink():
            path.unlink()
        return
    if isinstance(content, tuple) and content[0] == 'symlink':
        if path.exists() or path.is_symlink():
            path.unlink()
        os.symlink(content[1], path)
        return
    if isinstance(content, bytes):
        path.write_bytes(content)
    else:
        path.write_text(content, encoding='utf-8')


class Fixture:
    def __init__(self, test, base_files, merge_changes=None, *, pr_number=1234, run_id=77):
        self.test = test
        self.root = Path(tempfile.mkdtemp(prefix='go-package-impact-'))
        test.addCleanup(shutil.rmtree, self.root, ignore_errors=True)
        self.repo = self.root / 'repo'
        self.repo.mkdir()
        self.env = git_fixture_env()
        self.git('init', '-q')
        self.git('config', 'user.name', 'Fixture')
        self.git('config', 'user.email', 'fixture@example.org')
        self.pr_number = pr_number
        self.run_id = run_id
        files = {
            '.github/workflows/backend-tests.yml': WORKFLOW,
            '.github/scripts/repository-test-shard.py': REPOSITORY_SCRIPT,
        }
        files.update(copy.deepcopy(base_files))
        for name, content in files.items():
            write_path(self.repo / name, content)
        self.base = self.commit('base')
        for name, content in (merge_changes or {}).items():
            write_path(self.repo / name, content)
        self.head = self.commit('head')
        merge_tree = self.git('rev-parse', 'HEAD^{tree}')
        self.merge = self.git(
            'commit-tree', merge_tree, '-p', self.base, '-p', self.head, '-m',
            f'Merge {self.head} into {self.base}',
        )
        self.base_tree = self.git('rev-parse', f'{self.base}^{{tree}}')
        self.head_tree = self.git('rev-parse', f'{self.head}^{{tree}}')
        self.merge_tree = self.git('rev-parse', f'{self.merge}^{{tree}}')
        self.base_snapshot = self.root / 'snapshots' / 'base'
        self.merge_snapshot = self.root / 'snapshots' / 'merge'
        self.export_snapshot(self.base, self.base_snapshot)
        self.export_snapshot(self.merge, self.merge_snapshot)
        self.toolchain = self.read_toolchain()
        self.checkout_log = self.write_checkout_log()

    def git(self, *args, check=True):
        env = dict(self.env)
        result = subprocess.run(
            ['git', *args], cwd=self.repo, env=env, capture_output=True, text=True, check=False
        )
        if check and result.returncode:
            raise AssertionError(f'git {args} failed: {result.stderr}')
        return result.stdout.strip()

    def commit(self, label):
        self.git('add', '-A')
        self.git('commit', '-qm', label)
        return self.git('rev-parse', 'HEAD')

    def export_snapshot(self, commit, destination):
        destination.mkdir(parents=True, exist_ok=True)
        raw = subprocess.check_output(['git', 'archive', '--format=tar', commit], cwd=self.repo, env=self.env)
        with tarfile.open(fileobj=io.BytesIO(raw)) as archive:
            archive.extractall(destination, filter='data')

    def read_toolchain(self):
        version = subprocess.check_output(['go', 'version'], text=True)
        match = re.search(r'go version (go\S+)', version)
        go_version = match.group(1) if match else None
        gomodcache = subprocess.check_output(['go', 'env', 'GOMODCACHE'], text=True).strip()
        gocache = subprocess.check_output(['go', 'env', 'GOCACHE'], text=True).strip()
        return {
            'go_version': go_version,
            'goos': 'linux',
            'goarch': 'amd64',
            'cgo_enabled': True,
            'go_flags': '-trimpath',
            'gomodcache': gomodcache,
            'gocache': gocache,
        }

    def write_checkout_log(self):
        path = self.root / f'checkout-{self.pr_number}.log'
        lines = [
            '2026-12-16T15:48:37.5355137Z [command]/usr/bin/git fetch +refs/heads/*:refs/remotes/origin/* '
            f'+{self.merge}:refs/remotes/pull/{self.pr_number}/merge',
            f'2026-12-16T15:48:59.5016660Z  * [new ref]               {self.merge} -> pull/{self.pr_number}/merge',
            '2026-12-16T15:48:59.5019229Z ##[group]Checking out the ref',
            f'2026-12-16T15:48:59.5019445Z [command]/usr/bin/git checkout --progress --force '
            f'refs/remotes/pull/{self.pr_number}/merge',
            f'2026-12-16T15:49:01.7455671Z HEAD is now at {self.merge[:10]} '
            f'Merge {self.head} into {self.base}',
            '2026-12-16T15:49:01.7557907Z [command]/usr/bin/git log -1 --format=%H',
            f'2026-12-16T15:49:01.7581131Z {self.merge}',
            '2026-12-16T15:49:02.1170271Z run=true',
        ]
        path.write_text('\n'.join(lines) + '\n', encoding='utf-8')
        return path

    def sha(self, path):
        return hashlib.sha256(Path(path).read_bytes()).hexdigest()

    def manifest(self, **overrides):
        default_jobs = make_jobs(1, self.run_id)
        result = {
            'version': 1,
            'repository': 'kdlbs/kandev',
            'repository_dir': str(self.repo),
            'module_root': 'apps/backend',
            'pr': {
                'number': self.pr_number,
                'draft': False,
                'state': 'open',
                'event': 'pull_request',
            },
            'revisions': {
                'base': self.base,
                'head': self.head,
                'merge': self.merge,
                'base_tree': self.base_tree,
                'head_tree': self.head_tree,
                'merge_tree': self.merge_tree,
            },
            'snapshots': {
                'base': {'path': str(self.base_snapshot), 'scopes': ['.']},
                'merge': {'path': str(self.merge_snapshot), 'scopes': ['.']},
            },
            'workflow': {
                'path': '.github/workflows/backend-tests.yml',
                'repository_test_shard': '.github/scripts/repository-test-shard.py',
                'sha256': self.sha(self.merge_snapshot / '.github/workflows/backend-tests.yml'),
                'repository_test_shard_sha256': self.sha(
                    self.merge_snapshot / '.github/scripts/repository-test-shard.py'
                ),
            },
            'checkout': {
                'job_id': default_jobs[0]['id'],
                'log_path': str(self.checkout_log),
                'sha256': self.sha(self.checkout_log),
            },
            'run': {
                'id': self.run_id,
                'attempt': 1,
                'head_sha': self.head,
                'event': 'pull_request',
                'path': '.github/workflows/backend-tests.yml',
                'status': 'completed',
                'conclusion': 'success',
                'attempts': [{
                    'attempt': 1,
                    'status': 'completed',
                    'conclusion': 'success',
                    'head_sha': self.head,
                    'event': 'pull_request',
                }],
            },
            'jobs': default_jobs,
            'artifacts': [],
            'history': [],
            'toolchain': self.toolchain,
            'retrieval': {'seconds': 0.25, 'bytes': 1024, 'method': 'fixture'},
        }
        result.update(overrides)
        return result

    def linux_packages(self):
        env = dict(self.env)
        env.update({
            'GOOS': 'linux', 'GOARCH': 'amd64', 'CGO_ENABLED': '1',
            'GOFLAGS': '-trimpath', 'GOPROXY': 'off', 'GOSUMDB': 'off',
            'GOTOOLCHAIN': 'local', 'GOWORK': 'off', 'GOENV': 'off',
            'GOMODCACHE': self.toolchain['gomodcache'],
            'GOCACHE': self.toolchain['gocache'],
        })
        result = subprocess.run(
            ['go', 'list', '-mod=readonly', './...'], cwd=self.merge_snapshot / 'apps/backend',
            env=env, capture_output=True, text=True, check=True,
        )
        return sorted(name for name in result.stdout.split() if name)

    def ordinary_packages(self):
        return [name for name in self.linux_packages() if name != SQLITE]


def analyze_projection(fixture, manifest):
    gaps = []
    measure = impact.Measure()
    context = impact.verify_manifest(manifest, fixture.root, measure, gaps)
    diff = impact.build_diff(manifest, context, gaps)
    discovery = impact.discover(manifest, context, measure)
    projection = impact.evaluate_projection(manifest, context, diff, discovery, measure)
    return projection, discovery, context, diff, gaps, measure


def make_jobs(attempt, run_id, conclusions=None):
    conclusions = dict(conclusions or {})
    jobs = []
    for index, name in enumerate(JOB_NAMES):
        conclusion = conclusions.get(name, 'skipped' if name.startswith('Sidebar resource bounds') else 'success')
        jobs.append({
            'id': 1000 + attempt * 100 + index,
            'run_id': run_id,
            'run_attempt': attempt,
            'name': name,
            'status': 'completed',
            'conclusion': conclusion,
        })
    return jobs


def write_artifact(root, attempt, name, producer_job_id, files, artifact_id):
    directory = root / 'artifacts' / f'attempt-{attempt}' / name
    directory.mkdir(parents=True, exist_ok=True)
    metadata = {}
    total = 0
    for relative, content in files.items():
        data = content.encode('utf-8') if isinstance(content, str) else content
        path = directory / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_bytes(data)
        metadata[relative] = {'sha256': hashlib.sha256(data).hexdigest(), 'bytes': len(data)}
        total += len(data)
    return {
        'name': name,
        'id': artifact_id,
        'producer_job_id': producer_job_id,
        'run_attempt': attempt,
        'expired': False,
        'size_in_bytes': total,
        'path': str(directory),
        'files': metadata,
    }


def default_events_by_shard(ordinary_packages, no_test=()):
    events = {1: [], 2: [], 3: [], 4: []}
    for package in sorted(ordinary_packages):
        shard = impact.package_shard(package)
        if package in no_test:
            events[shard].extend([
                {'Action': 'start', 'Package': package},
                {'Action': 'output', 'Package': package, 'Output': f'?   \t{package}\t[no test files]\n'},
                {'Action': 'skip', 'Package': package},
            ])
        else:
            events[shard].extend([
                {'Action': 'start', 'Package': package},
                {'Action': 'run', 'Package': package, 'Test': 'TestFixture'},
                {'Action': 'pass', 'Package': package, 'Test': 'TestFixture'},
                {'Action': 'pass', 'Package': package},
            ])
    return events


def build_artifacts(fixture, attempt, jobs, ordinary_packages, *, no_test=(),
                    stream_mutator=None, repo_mutator=None, id_base=None, data_root=None):
    jobs_by_name = {job['name']: job for job in jobs}
    data_root = data_root or fixture.root
    next_id = id_base or (5000 + attempt * 100)
    events = default_events_by_shard(ordinary_packages, no_test=no_test)
    if stream_mutator:
        stream_mutator(events)

    def new_artifact(name, producer_name, files):
        nonlocal next_id
        artifact = write_artifact(
            data_root, attempt, name, jobs_by_name[producer_name]['id'], files, next_id
        )
        next_id += 1
        return artifact

    artifacts = []
    for shard in (1, 2, 3, 4):
        files = {
            f'test-results-{shard}.json': ''.join(json.dumps(event) + '\n' for event in events[shard]),
            f'coverage-{shard}.out': 'mode: atomic\n',
        }
        artifacts.append(new_artifact(f'backend-test-results-{shard}', f'Backend Tests ({shard}/4)', files))
    inventory = sorted(['TestAlpha', 'TestBeta', 'TestGamma', 'TestDelta', 'TestEpsilon', 'TestZeta'])
    specs = {}
    for mode in ('normal', 'postgres'):
        for shard in (1, 2, 3):
            selected = sorted(inventory)[shard - 1::3]
            selection = {
                'package': SQLITE,
                'mode': mode,
                'shard': shard,
                'total': 3,
                'source': fixture.merge,
                'inventory': inventory,
                'selected': selected,
                'complete': True,
            }
            inventory_events = [{'Action': 'start', 'Package': SQLITE}]
            inventory_events += [
                {'Action': 'output', 'Package': SQLITE, 'Output': name + '\n'} for name in inventory
            ]
            inventory_events.append({'Action': 'pass', 'Package': SQLITE})
            result_events = [{'Action': 'start', 'Package': SQLITE}]
            for name in selected:
                result_events += [
                    {'Action': 'run', 'Package': SQLITE, 'Test': name},
                    {'Action': 'pass', 'Package': SQLITE, 'Test': name},
                ]
            result_events.append({'Action': 'pass', 'Package': SQLITE})
            specs[(mode, shard)] = {
                'selection': selection,
                'inventory_events': inventory_events,
                'result_events': result_events,
                'extra_files': {},
            }
    if repo_mutator:
        repo_mutator(specs)
    for (mode, shard), spec in specs.items():
        prefix = 'backend-repository' if mode == 'normal' else 'postgres-repository'
        producer = f'Backend Repository ({shard}/3)' if mode == 'normal' else f'Backend Postgres ({shard})'
        files = {
            'selection.json': json.dumps(spec['selection'], indent=2) + '\n',
            'inventory.jsonl': ''.join(json.dumps(event) + '\n' for event in spec['inventory_events']),
            'results.jsonl': ''.join(json.dumps(event) + '\n' for event in spec['result_events']),
        }
        if mode == 'normal':
            files['coverage.out'] = 'mode: atomic\n'
        files.update(spec['extra_files'])
        artifacts.append(new_artifact(f'{prefix}-{shard}', producer, files))
    return artifacts


def fork_manifest(fixture, manifest):
    clone = copy.deepcopy(manifest)
    root = Path(tempfile.mkdtemp(dir=fixture.root))
    for entry in clone['artifacts']:
        destination = root / entry['name']
        shutil.copytree(entry['path'], destination)
        entry['path'] = str(destination)
    for historical in clone.get('history', []):
        for entry in historical.get('artifacts', []):
            destination = root / f"history-{historical['attempt']}-{entry['name']}"
            shutil.copytree(entry['path'], destination)
            entry['path'] = str(destination)
    return clone


def artifact_entry(manifest, name):
    matches = [item for item in manifest['artifacts'] if item['name'] == name]
    assert len(matches) == 1, name
    return matches[0]


def rewrite_artifact_file(manifest, name, relative, content):
    entry = artifact_entry(manifest, name)
    data = content.encode('utf-8') if isinstance(content, str) else content
    path = Path(entry['path']) / relative
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(data)
    entry['files'][relative] = {'sha256': hashlib.sha256(data).hexdigest(), 'bytes': len(data)}


def read_jsonl(path):
    return [json.loads(line) for line in Path(path).read_text(encoding='utf-8').splitlines() if line.strip()]


def run_reconcile(manifest, context, projection, diff_info, workflow_info, fixture):
    gaps = []
    measure = impact.Measure()
    manifest = copy.deepcopy(manifest)
    manifest['_base_dir'] = str(fixture.root)
    result = impact.reconcile_evidence(
        manifest, context, projection, diff_info, workflow_info, measure, gaps
    )
    result['gaps'] = gaps
    return result


class GoPackageImpactTests(unittest.TestCase):
    def test_paired_graph(self):
        base = base_module()
        # Source change: exact closure across base/merge with test edges and platform-only consumers.
        fixture = Fixture(self, base, {
            'apps/backend/leaf/leaf.go': 'package leaf\n\nfunc Value() int { return 5 }\n',
        })
        manifest = fixture.manifest()
        projection, discovery, context, diff_info, gaps, _ = analyze_projection(fixture, manifest)
        self.assertEqual(projection['mode'], 'selected')
        self.assertEqual(gaps, [])
        prop = set(projection['proposed_ordinary_packages'])
        self.assertIn(f'{MODULE}/leaf', prop)
        self.assertIn(f'{MODULE}/consumer', prop)
        self.assertIn(f'{MODULE}/internal_tester', prop)
        self.assertIn(f'{MODULE}/external_tester', prop)
        self.assertNotIn(f'{MODULE}/unrelated', prop)
        self.assertNotIn(f'{MODULE}/asset_user', prop)
        self.assertIn(f'{MODULE}/winconsumer', projection['platform_only_consumers'])
        self.assertNotIn(f'{MODULE}/winconsumer', prop)
        leaf = projection['affected_packages'][f'{MODULE}/leaf']
        self.assertEqual(leaf['class'], 'ordinary')
        self.assertIn({'path': 'leaf/leaf.go', 'role': 'source'}, [
            {'path': item['path'], 'role': item['role']} for item in leaf['direct']
        ])
        consumer = projection['affected_packages'][f'{MODULE}/consumer']
        self.assertTrue(any(
            item['dependency'] == f'{MODULE}/leaf' and item['edge'] == 'Imports'
            for item in consumer['via']
        ))
        internal = projection['affected_packages'][f'{MODULE}/internal_tester']
        self.assertTrue(any(item['edge'] == 'TestImports' for item in internal['via']))
        external = projection['affected_packages'][f'{MODULE}/external_tester']
        self.assertTrue(any(item['edge'] == 'XTestImports' for item in external['via']))
        win = projection['affected_packages'][f'{MODULE}/winconsumer']
        self.assertEqual(win['class'], 'platform_only')
        self.assertTrue(all(variant.startswith('windows') for variant in win['variants']))
        race_win = projection['affected_packages'][f'{MODULE}/windowsraceconsumer']
        self.assertEqual(race_win['class'], 'platform_only')
        self.assertIn('windows-race', race_win['variants'])
        self.assertNotIn('windows-race-fts5', race_win['variants'])
        self.assertIn(f'{MODULE}/windowsraceconsumer', projection['platform_only_consumers'])
        self.assertEqual([item['kind'] for item in projection['changed_paths']], ['go-source'])

        # Embedded asset: owner and its consumers are affected; source siblings are not.
        fixture = Fixture(self, base, {'apps/backend/assetpkg/data.txt': 'changed asset\n'})
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'selected')
        prop = set(projection['proposed_ordinary_packages'])
        self.assertIn(f'{MODULE}/assetpkg', prop)
        self.assertIn(f'{MODULE}/asset_user', prop)
        self.assertNotIn(f'{MODULE}/consumer', prop)
        self.assertEqual(projection['changed_paths'][0]['kind'], 'embedded-asset')
        self.assertEqual(
            projection['affected_packages'][f'{MODULE}/assetpkg']['direct'][0]['role'], 'embed'
        )

        # Shared repository input retains full coverage with a reason.
        fixture = Fixture(self, base, {'.github/scripts/shared.sh': '#!/bin/sh\n'})
        manifest = fixture.manifest()
        projection, discovery, *_ = analyze_projection(fixture, manifest)
        self.assertEqual(projection['mode'], 'full')
        self.assertIn('shared-input', [reason['code'] for reason in projection['reasons']])
        self.assertEqual(
            projection['proposed_ordinary_packages'], fixture.ordinary_packages()
        )
        self.assertTrue(projection['diagnostic_closure']['complete'])

        # Structural input (a symlink) projects full with an explanation.
        fixture = Fixture(self, base, {'.github/structural-link': ('symlink', 'target')})
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'full')
        self.assertIn('structural-change', [reason['code'] for reason in projection['reasons']])

        # Unowned module input (not Go and not embedded) retains full coverage.
        base_with_unknown = dict(base)
        base_with_unknown['apps/backend/unknown/fixture.dat'] = 'not embedded\n'
        fixture = Fixture(self, base_with_unknown, {'apps/backend/unknown/fixture.dat': 'still not embedded\n'})
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'full')
        self.assertIn('unowned-input', [reason['code'] for reason in projection['reasons']])

        # Ownership and generated status must hold independently in both revisions.
        # Make the base side darwin-only and the merge side buildable.
        base_darwin = dict(base)
        base_darwin['apps/backend/leaf/extra.go'] = (
            '//go:build darwin\n\npackage leaf\n\nconst Extra = 1\n'
        )
        fixture = Fixture(self, base_darwin, {
            'apps/backend/leaf/extra.go': 'package leaf\n\nconst Extra = 2\n',
        })
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'full')
        self.assertIn('unowned-input', [reason['code'] for reason in projection['reasons']])
        self.assertEqual(projection['proposed_ordinary_packages'], fixture.ordinary_packages())

        base_plain_extra = dict(base)
        base_plain_extra['apps/backend/leaf/extra.go'] = 'package leaf\n\nconst Extra = 1\n'
        fixture = Fixture(self, base_plain_extra, {
            'apps/backend/leaf/extra.go': (
                '//go:build darwin\n\npackage leaf\n\nconst Extra = 2\n'
            ),
        })
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'full')
        self.assertIn('unowned-input', [reason['code'] for reason in projection['reasons']])
        self.assertEqual(projection['proposed_ordinary_packages'], fixture.ordinary_packages())

        base_generated_extra = dict(base_plain_extra)
        base_generated_extra['apps/backend/leaf/extra.go'] = (
            '// Code generated by demo. DO NOT EDIT.\n\npackage leaf\n\nconst Extra = 1\n'
        )
        fixture = Fixture(self, base_generated_extra, {
            'apps/backend/leaf/extra.go': 'package leaf\n\nconst Extra = 2\n',
        })
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'full')
        self.assertIn('generated-change', [reason['code'] for reason in projection['reasons']])
        self.assertEqual(projection['proposed_ordinary_packages'], fixture.ordinary_packages())

        fixture = Fixture(self, base_plain_extra, {
            'apps/backend/leaf/extra.go': (
                '// Code generated by demo. DO NOT EDIT.\n\npackage leaf\n\nconst Extra = 2\n'
            ),
        })
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'full')
        self.assertIn('generated-change', [reason['code'] for reason in projection['reasons']])
        self.assertEqual(projection['proposed_ordinary_packages'], fixture.ordinary_packages())

        # Long preambles past the old 8192-byte cap keep both transitions full.
        long_preamble = '// license notice\n' * 500
        marker = '// Code generated by independent-fixture. DO NOT EDIT.\n\n'
        base_long_generated = dict(base_plain_extra)
        base_long_generated['apps/backend/leaf/extra.go'] = (
            long_preamble + marker + 'package leaf\n\nconst Extra = 1\n'
        )
        fixture = Fixture(self, base_long_generated, {
            'apps/backend/leaf/extra.go': long_preamble + 'package leaf\n\nconst Extra = 2\n',
        })
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'full')
        reason = next(
            item for item in projection['reasons'] if item['code'] == 'generated-change'
        )
        self.assertEqual(reason['revisions'], ['base'])
        self.assertEqual(projection['proposed_ordinary_packages'], fixture.ordinary_packages())

        base_long_plain = dict(base_plain_extra)
        base_long_plain['apps/backend/leaf/extra.go'] = (
            long_preamble + 'package leaf\n\nconst Extra = 1\n'
        )
        fixture = Fixture(self, base_long_plain, {
            'apps/backend/leaf/extra.go': (
                long_preamble + marker + 'package leaf\n\nconst Extra = 2\n'
            ),
        })
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'full')
        reason = next(
            item for item in projection['reasons'] if item['code'] == 'generated-change'
        )
        self.assertEqual(reason['revisions'], ['merge'])
        self.assertEqual(projection['proposed_ordinary_packages'], fixture.ordinary_packages())

        # Module and generated inputs also retain full coverage with reasons.
        fixture = Fixture(self, base, {
            'apps/backend/go.mod': 'module github.com/kandev/kandev\n\ngo 1.26.0\n\n// changed\n',
        })
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'full')
        self.assertIn('module-change', [reason['code'] for reason in projection['reasons']])

        generated_base = dict(base)
        generated_base['apps/backend/leaf/generated.go'] = (
            '// Code generated by fixture. DO NOT EDIT.\n\npackage leaf\n\nvar Generated = 1\n'
        )
        fixture = Fixture(self, generated_base, {
            'apps/backend/leaf/generated.go': (
                '// Code generated by fixture. DO NOT EDIT.\n\npackage leaf\n\nvar Generated = 2\n'
            ),
        })
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'full')
        self.assertIn('generated-change', [reason['code'] for reason in projection['reasons']])

        # Rename, delete and addition keep old and new ownership edges.
        fixture = Fixture(self, base, {
            'apps/backend/leaf/helper.go': None,
            'apps/backend/leaf/renamed_helper.go': 'package leaf\n\nfunc helper() int { return 2 }\n',
        })
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'full')
        self.assertIn('structural-change', [reason['code'] for reason in projection['reasons']])
        self.assertEqual(projection['proposed_ordinary_packages'], fixture.ordinary_packages())
        self.assertEqual({item['status'] for item in projection['changed_paths']}, {'D', 'A'})
        diagnostic = set(projection['diagnostic_closure']['ordinary_proposed'])
        self.assertIn(f'{MODULE}/leaf', diagnostic)
        self.assertIn(f'{MODULE}/consumer', diagnostic)
        self.assertNotIn(f'{MODULE}/unrelated', diagnostic)

        fixture = Fixture(self, base, {'apps/backend/leaf/extra.go': None})
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'full')
        self.assertEqual(projection['proposed_ordinary_packages'], fixture.ordinary_packages())
        self.assertIn('structural-change', [reason['code'] for reason in projection['reasons']])
        diagnostic = set(projection['diagnostic_closure']['ordinary_proposed'])
        self.assertIn(f'{MODULE}/leaf', diagnostic)
        self.assertIn(f'{MODULE}/consumer', diagnostic)

        fixture = Fixture(self, base, {
            'apps/backend/newconsumer/new.go': (
                'package newconsumer\n\nimport "github.com/kandev/kandev/leaf"\n\n'
                'var _ = leaf.Value\n'
            ),
        })
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'full')
        self.assertEqual(projection['proposed_ordinary_packages'], fixture.ordinary_packages())
        self.assertIn(f'{MODULE}/newconsumer', projection['diagnostic_closure']['ordinary_proposed'])

        # Build variants contribute variant ownership and separate platform-only consumers.
        fixture = Fixture(self, base, {'apps/backend/racepkg/race_only.go': '//go:build race\n\npackage racepkg\n\nvar R int = 1\n'})
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'selected')
        variants = projection['affected_packages'][f'{MODULE}/racepkg']['variants']
        self.assertIn('linux-race', variants)
        self.assertIn('windows-race-fts5', variants)
        self.assertNotIn('linux', variants)
        self.assertEqual(projection['affected_packages'][f'{MODULE}/racepkg']['class'], 'variant_only')
        self.assertIn(f'{MODULE}/racepkg', projection['variant_only_consumers'])
        self.assertNotIn(f'{MODULE}/racepkg', projection['proposed_ordinary_packages'])

        fixture = Fixture(self, base, {'apps/backend/taggedpkg/sqlite_only.go': '//go:build sqlite_fts5\n\npackage taggedpkg\n\nvar S int = 1\n'})
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'selected')
        variants = projection['affected_packages'][f'{MODULE}/taggedpkg']['variants']
        self.assertEqual(variants, ['linux-sqlite_fts5'])
        self.assertEqual(projection['affected_packages'][f'{MODULE}/taggedpkg']['class'], 'variant_only')
        self.assertNotIn(f'{MODULE}/taggedpkg', projection['proposed_ordinary_packages'])

        fixture = Fixture(self, base, {
            'apps/backend/winconsumer/win_only_windows.go': (
                '//go:build windows\n\npackage winconsumer\n\nimport "github.com/kandev/kandev/leaf"\n\n'
                'var _ = leaf.Value\n// changed\n'
            ),
        })
        projection, *_ = analyze_projection(fixture, fixture.manifest())
        self.assertEqual(projection['mode'], 'selected')
        self.assertIn(f'{MODULE}/winconsumer', projection['platform_only_consumers'])
        self.assertNotIn(f'{MODULE}/winconsumer', projection['proposed_ordinary_packages'])

        # Missing platform variant: projection must retain full coverage with an explanation.
        fixture = Fixture(self, base, {
            'apps/backend/leaf/leaf.go': 'package leaf\n\nfunc Value() int { return 9 }\n',
        })
        manifest = fixture.manifest()
        projection, discovery, context, diff_info, gaps, measure = analyze_projection(fixture, manifest)
        discovery['inventories']['windows']['merge'] = None
        discovery['errors'].append({
            'code': 'graph-failed', 'tree': 'merge', 'configuration': 'windows',
            'detail': 'simulated unavailable platform',
        })
        discovery['complete'] = False
        degraded = impact.evaluate_projection(manifest, context, diff_info, discovery, measure)
        self.assertEqual(degraded['mode'], 'full')
        self.assertIn('unavailable-variant', [reason['code'] for reason in degraded['reasons']])
        self.assertEqual(degraded['proposed_ordinary_packages'], fixture.ordinary_packages())
        self.assertTrue(degraded['diagnostic_closure']['ordinary_proposed'])
        self.assertFalse(degraded['discovery']['complete'])
        self.assertFalse(degraded['diagnostic_closure']['complete'])

        # Explicit full override wins over an eligible candidate diff.
        manifest = fixture.manifest(override=True)
        projection, discovery, context, diff_info, gaps, measure = analyze_projection(fixture, manifest)
        self.assertEqual(projection['mode'], 'full')
        self.assertIn('operator-override', [reason['code'] for reason in projection['reasons']])
        self.assertEqual(projection['proposed_ordinary_packages'], fixture.ordinary_packages())

    def test_recovered_miss(self):
        base = base_module()
        for index in range(1, 9):
            base[f'apps/backend/pad{index}/pad.go'] = f'package pad{index}\n\nvar V = {index}\n'
        fixture = Fixture(self, base, {
            'apps/backend/leaf/leaf.go': 'package leaf\n\nfunc Value() int { return 7 }\n',
        })
        ordinary = fixture.ordinary_packages()
        inside = f'{MODULE}/leaf'
        outside_candidates = [
            package for package in ordinary
            if package not in {inside, f'{MODULE}/consumer', f'{MODULE}/internal_tester', f'{MODULE}/external_tester'}
            and impact.package_shard(package) != impact.package_shard(inside)
        ]
        self.assertTrue(outside_candidates)
        outside = outside_candidates[0]
        inside_shard = impact.package_shard(inside)
        outside_shard = impact.package_shard(outside)
        shards = {impact.package_shard(package) for package in ordinary}
        self.assertGreaterEqual(len(shards), 3)
        spare_shard = next(shard for shard in shards if shard not in (inside_shard, outside_shard))

        manifest = fixture.manifest()

        def attempt1_streams(events):
            for shard in events:
                events[shard] = [
                    event for event in events[shard]
                    if event.get('Package') not in (inside, outside)
                ]
            events[inside_shard].extend([
                {'Action': 'start', 'Package': inside},
                {'Action': 'run', 'Package': inside, 'Test': 'TestKept'},
                {'Action': 'run', 'Package': inside, 'Test': 'TestKept/sub'},
                {'Action': 'fail', 'Package': inside, 'Test': 'TestKept/sub'},
                {'Action': 'fail', 'Package': inside, 'Test': 'TestKept'},
                {'Action': 'fail', 'Package': inside},
            ])
            events[outside_shard].extend([
                {'Action': 'start', 'Package': outside},
                {'Action': 'build-fail', 'ImportPath': outside},
                {'Action': 'run', 'Package': outside, 'Test': 'TestOutside'},
                {'Action': 'fail', 'Package': outside, 'Test': 'TestOutside'},
                {'Action': 'fail', 'Package': outside},
            ])

        def attempt2_streams(events):
            for shard in events:
                events[shard] = [
                    event for event in events[shard]
                    if event.get('Package') not in (inside, outside)
                ]
            events[inside_shard].extend([
                {'Action': 'start', 'Package': inside},
                {'Action': 'run', 'Package': inside, 'Test': 'TestKept'},
                {'Action': 'run', 'Package': inside, 'Test': 'TestKept/sub'},
                {'Action': 'fail', 'Package': inside, 'Test': 'TestKept/sub'},
                {'Action': 'fail', 'Package': inside, 'Test': 'TestKept'},
                {'Action': 'fail', 'Package': inside},
            ])
            events[outside_shard].extend([
                {'Action': 'start', 'Package': outside},
                {'Action': 'run', 'Package': outside, 'Test': 'TestOutside'},
                {'Action': 'pass', 'Package': outside, 'Test': 'TestOutside'},
                {'Action': 'pass', 'Package': outside},
            ])

        manifest['run']['attempt'] = 2
        manifest['run']['conclusion'] = 'failure'
        manifest['run']['attempts'] = [
            {'attempt': 1, 'status': 'completed', 'conclusion': 'failure', 'head_sha': fixture.head, 'event': 'pull_request'},
            {'attempt': 2, 'status': 'completed', 'conclusion': 'failure', 'head_sha': fixture.head, 'event': 'pull_request'},
        ]
        manifest['jobs'] = make_jobs(2, fixture.run_id, {
            f'Backend Tests ({inside_shard}/4)': 'failure', 'Run Backend Tests': 'failure',
        })
        manifest['artifacts'] = build_artifacts(
            fixture, 2, manifest['jobs'], ordinary, stream_mutator=attempt2_streams,
            id_base=6300, data_root=fixture.root / 'selected'
        )
        history_conclusions = {
            f'Backend Tests ({inside_shard}/4)': 'failure',
            f'Backend Tests ({outside_shard}/4)': 'failure',
            'Run Backend Tests': 'failure',
        }
        manifest['history'] = [{
            'attempt': 1,
            'jobs': make_jobs(1, fixture.run_id, history_conclusions),
            'artifacts': build_artifacts(
                fixture, 1, make_jobs(1, fixture.run_id, history_conclusions), ordinary,
                stream_mutator=attempt1_streams,
                id_base=6400, data_root=fixture.root / 'history'
            ),
        }]
        # The checkout producer must be the selected attempt's changes job.
        manifest['checkout']['job_id'] = manifest['jobs'][0]['id']

        prepared = analyze_projection(fixture, manifest)
        projection, discovery, context, diff_info, gaps, measure = prepared
        workflow_info = impact.expand_workflow_jobs(
            context['workflow'], [record['path'] for record in diff_info['records']]
        )
        baseline = run_reconcile(manifest, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(baseline['complete'], baseline['gaps'])
        self.assertFalse(baseline['eligible'])
        self.assertEqual(projection['mode'], 'selected')
        self.assertIn(inside, projection['proposed_ordinary_packages'])
        self.assertNotIn(outside, projection['proposed_ordinary_packages'])
        misses = baseline['misses']
        outside_misses = [
            failure for failure in misses
            if failure['package'] == outside and failure['test'] == 'TestOutside'
        ]
        self.assertTrue(outside_misses)
        self.assertTrue(outside_misses[0]['recovered'])
        self.assertEqual(outside_misses[0]['attempt'], 1)
        kinds = [failure['kind'] for failure in misses if failure['package'] == outside and failure['attempt'] == 1]
        self.assertEqual(kinds[:3], ['build', 'test', 'package'])
        retained = baseline['retained_failures']
        kept = [
            failure for failure in retained
            if failure['package'] == inside and failure['attempt'] == 2
        ]
        self.assertTrue(any(failure['test'] == 'TestKept' for failure in kept))
        self.assertFalse(any(failure['package'] == inside and failure['test'] == 'TestKept' for failure in misses))
        leaf_order = [
            failure['kind'] for failure in baseline['failures']
            if failure['attempt'] == 2 and failure['package'] == inside
        ]
        self.assertEqual(leaf_order, ['subtest', 'test', 'package'])

        # Incomplete history: remove another shard archive from the selected attempt.
        broken = copy.deepcopy(manifest)
        broken['artifacts'] = [
            entry for entry in broken['artifacts']
            if entry['name'] != f'backend-test-results-{spare_shard}'
        ]
        result = run_reconcile(broken, context, projection, diff_info, workflow_info, fixture)
        self.assertFalse(result['complete'])
        self.assertFalse(result['eligible'])
        self.assertTrue(any(gap['code'] == 'missing-artifact' for gap in result['gaps']))
        self.assertTrue(any(
            failure['package'] == outside and failure['test'] == 'TestOutside' and failure['recovered']
            for failure in result['misses']
        ))
        self.assertTrue(any(
            failure['package'] == inside and failure['test'] == 'TestKept'
            for failure in result['retained_failures']
        ))

        # Stale retry metadata leaves the comparison incomplete while retaining known misses.
        stale = copy.deepcopy(manifest)
        stale['run']['attempts'].append({
            'attempt': 0, 'status': 'completed', 'conclusion': 'failure',
            'head_sha': 'f' * 40, 'event': 'pull_request',
        })
        stale['history'].append({'attempt': 0, 'jobs': [], 'artifacts': []})
        result = run_reconcile(stale, context, projection, diff_info, workflow_info, fixture)
        self.assertFalse(result['complete'])
        self.assertFalse(result['eligible'])
        self.assertTrue(any(gap['code'] in ('stale-retry', 'unverified-attempt') for gap in result['gaps']))
        self.assertTrue(any(
            failure['package'] == outside and failure['test'] == 'TestOutside' and failure['recovered']
            for failure in result['misses']
        ))
        self.assertTrue(any(
            failure['package'] == inside and failure['test'] == 'TestKept'
            for failure in result['retained_failures']
        ))

        # Ambiguous duplicate artifact evidence also blocks comparison.
        ambiguous = copy.deepcopy(manifest)
        duplicate = copy.deepcopy(ambiguous['history'][0]['artifacts'][0])
        duplicate['name'] = f'backend-test-results-{spare_shard}'
        existing = next(
            entry for entry in ambiguous['history'][0]['artifacts']
            if entry['name'] == duplicate['name']
        )
        duplicate['id'] = existing['id'] + 9000
        duplicate['producer_job_id'] = existing['producer_job_id']
        ambiguous['history'][0]['artifacts'].append(duplicate)
        result = run_reconcile(ambiguous, context, projection, diff_info, workflow_info, fixture)
        self.assertFalse(result['complete'])
        self.assertFalse(result['eligible'])
        self.assertTrue(any(gap['code'] == 'duplicate-artifact' for gap in result['gaps']))
        self.assertTrue(any(
            failure['package'] == outside and failure['test'] == 'TestOutside' and failure['recovered']
            for failure in result['misses']
        ))

    def test_full_inventory(self):
        base = base_module()
        fixture = Fixture(self, base, {
            'apps/backend/leaf/leaf.go': 'package leaf\n\nfunc Value() int { return 6 }\n',
        })
        ordinary = fixture.ordinary_packages()
        no_test = {f'{MODULE}/unrelated'}
        jobs = make_jobs(1, fixture.run_id)
        artifacts = build_artifacts(fixture, 1, jobs, ordinary, no_test=no_test)
        manifest = fixture.manifest(jobs=jobs, artifacts=artifacts)
        manifest['checkout']['job_id'] = jobs[0]['id']
        report = impact.analyze(manifest, fixture.root)
        self.assertTrue(report['complete'], report['gaps'])
        self.assertTrue(report['eligible'], report['gaps'])
        self.assertTrue(report['narrowing_supported'])
        self.assertEqual(report['gaps'], [])
        self.assertEqual(report['misses'], [])
        self.assertEqual(report['retained_failures'], [])
        self.assertEqual(report['projection']['mode'], 'selected')
        self.assertIn(f'{MODULE}/leaf', report['projection']['proposed_ordinary_packages'])
        results = report['evidence']['ordinary']['package_results']
        self.assertEqual(set(results), set(ordinary))
        self.assertTrue(all(data['status'] in ('success', 'no_test') for data in results.values()))
        self.assertEqual(report['evidence']['ordinary']['no_test_packages'], [f'{MODULE}/unrelated'])
        self.assertEqual(set(report['evidence']['ordinary']['stream_status']), {
            f'backend-test-results-{n}' for n in (1, 2, 3, 4)
        })
        ordinary_outcomes = report['outcomes']['ordinary_packages']
        self.assertEqual(ordinary_outcomes['success'], len(ordinary) - len(no_test))
        self.assertEqual(ordinary_outcomes['justified_inapplicable'], len(no_test))
        self.assertEqual(ordinary_outcomes['missing_proof'], 0)
        normal = report['evidence']['repository']['normal']
        postgres = report['evidence']['repository']['postgres']
        self.assertEqual(set(normal['cohorts']), {'1', '2', '3'})
        self.assertEqual(set(postgres['cohorts']), {'1', '2', '3'})
        self.assertTrue(all(cohort['status'] == 'complete' for cohort in normal['cohorts'].values()))
        self.assertTrue(all(cohort['status'] == 'complete' for cohort in postgres['cohorts'].values()))
        self.assertEqual(len(normal['inventory']), 6)
        self.assertEqual(normal['inventory'], postgres['inventory'])
        self.assertEqual(report['outcomes']['jobs']['justified_inapplicable'], 1)
        self.assertEqual(report['outcomes']['jobs']['success'], len(JOB_NAMES) - 1)
        analysis = report['resources']['analysis']
        self.assertEqual(analysis['graph_calls'], 14)
        self.assertGreater(analysis['elapsed_seconds'], 0)
        self.assertGreater(analysis['cpu_seconds']['total'], 0)
        self.assertGreater(analysis['peak_memory_bytes'], 0)
        self.assertGreater(analysis['process_group_memory']['samples'], 0)
        self.assertEqual(
            analysis['process_group_memory']['peak_rss_bytes'], analysis['peak_memory_bytes']
        )
        self.assertIn('rusage_max_rss_bytes', analysis)
        self.assertIn('process-group', analysis['peak_memory_method'])
        self.assertGreater(impact.process_tree_rss_bytes(), 0)
        self.assertGreater(analysis['input_bytes']['evidence'], 0)
        self.assertGreater(analysis['input_bytes']['graph_output'], 0)
        self.assertIn('host', analysis)
        self.assertIn('cache', analysis)
        self.assertEqual(report['resources']['retrieval']['seconds'], 0.25)

        # Draft and ready PRs use identical verified rules.
        draft_manifest = copy.deepcopy(manifest)
        draft_manifest['pr']['draft'] = True
        draft = impact.analyze(draft_manifest, fixture.root)
        self.assertTrue(draft['sample']['pr']['draft'])
        self.assertEqual(draft['projection']['mode'], report['projection']['mode'])
        self.assertEqual(
            draft['projection']['proposed_ordinary_packages'],
            report['projection']['proposed_ordinary_packages'],
        )
        self.assertEqual(draft['complete'], report['complete'])
        self.assertEqual(draft['eligible'], report['eligible'])

        # Reuse the verified context for evidence mutation cases.
        gaps = []
        measure = impact.Measure()
        context = impact.verify_manifest(manifest, fixture.root, measure, gaps)
        diff_info = impact.build_diff(manifest, context, gaps)
        discovery = impact.discover(manifest, context, measure)
        projection = impact.evaluate_projection(manifest, context, diff_info, discovery, measure)
        workflow_info = impact.expand_workflow_jobs(
            context['workflow'], [record['path'] for record in diff_info['records']]
        )
        self.assertEqual(gaps, [])

        # Wrong shard ownership and unexpected package evidence are rejected.
        shard1 = f'backend-test-results-1'
        shard2 = f'backend-test-results-2'
        moved = fork_manifest(fixture, manifest)
        entry1 = artifact_entry(moved, shard1)
        entry2 = artifact_entry(moved, shard2)
        events1 = read_jsonl(Path(entry1['path']) / 'test-results-1.json')
        events2 = read_jsonl(Path(entry2['path']) / 'test-results-2.json')
        victim = next(event['Package'] for event in events1 if 'Package' in event)
        moved_events = [event for event in events1 if event.get('Package') == victim]
        events1 = [event for event in events1 if event.get('Package') != victim]
        events2 = events2 + moved_events
        rewrite_artifact_file(moved, shard1, 'test-results-1.json',
                              ''.join(json.dumps(event) + '\n' for event in events1))
        rewrite_artifact_file(moved, shard2, 'test-results-2.json',
                              ''.join(json.dumps(event) + '\n' for event in events2))
        result = run_reconcile(moved, context, projection, diff_info, workflow_info, fixture)
        self.assertFalse(result['complete'])
        self.assertFalse(result['eligible'])
        self.assertTrue(any(gap['code'] in ('wrong-shard', 'missing-terminal') for gap in result['gaps']))

        unexpected = fork_manifest(fixture, manifest)
        entry = artifact_entry(unexpected, shard1)
        stream = read_jsonl(Path(entry['path']) / 'test-results-1.json')
        ghost = f'{MODULE}/ghost'
        stream += [
            {'Action': 'start', 'Package': ghost},
            {'Action': 'pass', 'Package': ghost},
        ]
        rewrite_artifact_file(unexpected, shard1, 'test-results-1.json',
                              ''.join(json.dumps(event) + '\n' for event in stream))
        result = run_reconcile(unexpected, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'unexpected-package' for gap in result['gaps']))

        # Skip reason must be corroborated by a no-test output.
        bad_skip = fork_manifest(fixture, manifest)
        victim = f'{MODULE}/unrelated'
        victim_shard = impact.package_shard(victim)
        victim_entry = artifact_entry(bad_skip, f'backend-test-results-{victim_shard}')
        stream = read_jsonl(Path(victim_entry['path']) / f'test-results-{victim_shard}.json')
        stream = [
            event for event in stream
            if not (event.get('Package') == victim and event.get('Action') == 'output')
        ]
        rewrite_artifact_file(bad_skip, f'backend-test-results-{victim_shard}',
                              f'test-results-{victim_shard}.json',
                              ''.join(json.dumps(event) + '\n' for event in stream))
        result = run_reconcile(bad_skip, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'unexplained-skip' for gap in result['gaps']))
        self.assertFalse(result['complete'])

        # Cohort overlap/selection inconsistency is rejected.
        overlap = fork_manifest(fixture, manifest)
        selection = json.loads((Path(artifact_entry(overlap, 'backend-repository-2')['path'])
                                / 'selection.json').read_text())
        selection['selected'] = sorted(selection['inventory'])[:2]
        rewrite_artifact_file(overlap, 'backend-repository-2', 'selection.json',
                              json.dumps(selection, indent=2) + '\n')
        result = run_reconcile(overlap, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'invalid-selection' for gap in result['gaps']))
        self.assertFalse(result['complete'])

        # Missing terminal and malformed JSON leave gaps.
        missing_terminal = fork_manifest(fixture, manifest)
        first_package = next(
            package for package in ordinary if impact.package_shard(package) == 1
        )
        stream = read_jsonl(Path(artifact_entry(missing_terminal, shard1)['path']) / 'test-results-1.json')
        removed = False
        trimmed = []
        for event in stream:
            if (not removed and event.get('Package') == first_package
                    and event.get('Test') is None and event.get('Action') == 'pass'):
                removed = True
                continue
            trimmed.append(event)
        self.assertTrue(removed)
        rewrite_artifact_file(missing_terminal, shard1, 'test-results-1.json',
                              ''.join(json.dumps(event) + '\n' for event in trimmed))
        result = run_reconcile(missing_terminal, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'missing-terminal' for gap in result['gaps']))
        self.assertFalse(result['complete'])

        # Repository result streams must match selected top-level tests exactly.
        bad_results = fork_manifest(fixture, manifest)
        repo_entry = artifact_entry(bad_results, 'backend-repository-1')
        results_stream = read_jsonl(Path(repo_entry['path']) / 'results.jsonl')
        first_test = next(event['Test'] for event in results_stream if event.get('Test'))
        terminal = [event for event in results_stream
                    if event.get('Package') == SQLITE and not event.get('Test')
                    and event.get('Action') == 'pass'][-1]
        trimmed_results = [
            event for event in results_stream
            if event.get('Test') != first_test and event is not terminal
        ]
        trimmed_results += [
            {'Action': 'run', 'Package': SQLITE, 'Test': 'TestUnselected'},
            {'Action': 'pass', 'Package': SQLITE, 'Test': 'TestUnselected'},
            terminal,
        ]
        rewrite_artifact_file(
            bad_results, 'backend-repository-1', 'results.jsonl',
            ''.join(json.dumps(event) + '\n' for event in trimmed_results),
        )
        result = run_reconcile(bad_results, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] in ('unselected-test', 'missing-test') for gap in result['gaps']))
        self.assertFalse(result['complete'])

        malformed = fork_manifest(fixture, manifest)
        entry = artifact_entry(malformed, 'backend-test-results-3')
        content = (Path(entry['path']) / 'test-results-3.json').read_text() + '{not json\n'
        rewrite_artifact_file(malformed, 'backend-test-results-3', 'test-results-3.json', content)
        result = run_reconcile(malformed, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'malformed-json' for gap in result['gaps']))
        self.assertFalse(result['complete'])

        # Corrupted/truncated artifact bytes fail the recorded digest check.
        corrupt = fork_manifest(fixture, manifest)
        corrupt_entry = artifact_entry(corrupt, 'backend-test-results-2')
        corrupt_file = Path(corrupt_entry['path']) / 'test-results-2.json'
        corrupt_file.write_bytes(corrupt_file.read_bytes()[:20])
        result = run_reconcile(corrupt, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'artifact-integrity' for gap in result['gaps']))
        self.assertFalse(result['complete'])

        # Missing archive is identified before comparison and blocks narrowing.
        missing = fork_manifest(fixture, manifest)
        artifact_entry(missing, 'backend-test-results-4')['path'] = str(fixture.root / 'missing-archive')
        result = run_reconcile(missing, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'missing-archive' for gap in result['gaps']))
        self.assertTrue(any(item['artifact'] == 'backend-test-results-4'
                            for item in result['unavailable_inputs']))
        self.assertFalse(result['complete'])
        self.assertFalse(result['eligible'])

        # Cancellation leaves missing proof; job failure is preserved separately.
        cancelled = copy.deepcopy(manifest)
        next(job for job in cancelled['jobs'] if job['name'] == 'Backend Postgres 18')['conclusion'] = 'cancelled'
        result = run_reconcile(cancelled, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'job-not-completed' for gap in result['gaps']))
        self.assertFalse(result['complete'])
        self.assertEqual(result['evidence']['outcomes']['jobs']['missing_proof'], 1)

        failed_job = copy.deepcopy(manifest)
        next(job for job in failed_job['jobs'] if job['name'] == 'Backend Postgres 18')['conclusion'] = 'failure'
        result = run_reconcile(failed_job, context, projection, diff_info, workflow_info, fixture)
        self.assertFalse(result['eligible'])
        self.assertTrue(any(
            failure['kind'] == 'job' and failure['job'] == 'Backend Postgres 18'
            for failure in result['retained_failures']
        ))

        # Revision mismatch is rejected before comparison.
        bad_revision = copy.deepcopy(manifest)
        bad_revision['revisions']['merge'] = bad_revision['revisions']['base']
        bad_report = impact.analyze(bad_revision, fixture.root)
        self.assertTrue(any(gap['code'] in ('revision-unverified', 'unverified-snapshot')
                            for gap in bad_report['gaps']))
        self.assertFalse(bad_report['complete'])
        self.assertFalse(bad_report['eligible'])

        # Missing failure evidence for derived jobs and run conclusions is rejected.
        for failed_name in ('Backend Tests (1/4)', 'Backend Repository (3/3)', 'Run Backend Tests'):
            with self.subTest(failed_name=failed_name):
                derived = copy.deepcopy(manifest)
                for job in derived['jobs']:
                    if job['name'] in (failed_name, 'Run Backend Tests'):
                        job['conclusion'] = 'failure'
                derived['run']['conclusion'] = 'failure'
                result = run_reconcile(derived, context, projection, diff_info, workflow_info, fixture)
                self.assertFalse(result['complete'])
                self.assertFalse(result['eligible'])
                self.assertFalse(result['narrowing_supported'])
                self.assertTrue(any(gap['code'] == 'missing-failure-evidence' for gap in result['gaps']))
                self.assertTrue(result['failures'])
                self.assertTrue(any(failure['kind'] == 'job' for failure in result['failures']))

        run_only_failure = copy.deepcopy(manifest)
        run_only_failure['run']['conclusion'] = 'failure'
        result = run_reconcile(run_only_failure, context, projection, diff_info, workflow_info, fixture)
        self.assertFalse(result['complete'])
        self.assertFalse(result['eligible'])
        self.assertTrue(any(gap['code'] == 'missing-failure-evidence' for gap in result['gaps']))
        self.assertTrue(result['failures'])

        # Prior attempts must be accounted or proven to be no-job action_required holds.
        jobs_attempt2 = make_jobs(2, fixture.run_id)
        artifacts_attempt2 = build_artifacts(
            fixture, 2, jobs_attempt2, ordinary, no_test=no_test,
            id_base=8100, data_root=fixture.root / 'attempt-two',
        )
        prior_failure = copy.deepcopy(manifest)
        prior_failure['run']['attempt'] = 2
        prior_failure['run']['conclusion'] = 'success'
        prior_failure['run']['attempts'] = [
            {'attempt': 1, 'status': 'completed', 'conclusion': 'failure',
             'head_sha': fixture.head, 'event': 'pull_request'},
            {'attempt': 2, 'status': 'completed', 'conclusion': 'success',
             'head_sha': fixture.head, 'event': 'pull_request'},
        ]
        prior_failure['jobs'] = jobs_attempt2
        prior_failure['artifacts'] = artifacts_attempt2
        prior_failure['checkout']['job_id'] = jobs_attempt2[0]['id']
        result = run_reconcile(prior_failure, context, projection, diff_info, workflow_info, fixture)
        self.assertFalse(result['complete'])
        self.assertFalse(result['eligible'])
        self.assertTrue(any(gap['code'] == 'unaccounted-attempt' for gap in result['gaps']))

        prior_no_job = copy.deepcopy(prior_failure)
        prior_no_job['run']['attempts'][0] = {
            'attempt': 1, 'status': 'completed', 'conclusion': 'action_required',
            'head_sha': fixture.head, 'event': 'pull_request', 'job_count': 0,
        }
        result = run_reconcile(prior_no_job, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(result['complete'], result['gaps'])
        self.assertTrue(result['eligible'])
        self.assertEqual(result['evidence']['attempts']['verified_no_job'], [{
            'attempt': 1, 'conclusion': 'action_required', 'job_count': 0,
        }])

        unverified_hold = copy.deepcopy(prior_no_job)
        del unverified_hold['run']['attempts'][0]['job_count']
        result = run_reconcile(unverified_hold, context, projection, diff_info, workflow_info, fixture)
        self.assertFalse(result['complete'])
        self.assertTrue(any(gap['code'] == 'unaccounted-attempt' for gap in result['gaps']))

        missing_metadata = copy.deepcopy(prior_failure)
        missing_metadata['run']['attempts'] = [missing_metadata['run']['attempts'][1]]
        result = run_reconcile(missing_metadata, context, projection, diff_info, workflow_info, fixture)
        self.assertFalse(result['complete'])
        self.assertTrue(any(gap['code'] == 'missing-attempt-metadata'
                            for gap in result['gaps']))

        # Prior executed attempts require complete workflow jobs/artifacts evidence.
        prior_jobs = make_jobs(1, fixture.run_id)
        prior_artifacts = build_artifacts(
            fixture, 1, prior_jobs, ordinary, no_test=no_test,
            id_base=8300, data_root=fixture.root / 'prior-full',
        )
        prior_control = copy.deepcopy(prior_failure)
        prior_control['run']['attempts'][0]['conclusion'] = 'success'
        prior_control['history'] = [{
            'attempt': 1,
            'jobs': copy.deepcopy(prior_jobs),
            'artifacts': copy.deepcopy(prior_artifacts),
        }]
        control = run_reconcile(
            prior_control, context, projection, diff_info, workflow_info, fixture
        )
        self.assertTrue(control['complete'], control['gaps'])
        self.assertTrue(control['eligible'], control['gaps'])
        self.assertTrue(control['narrowing_supported'])

        explicit_hold = copy.deepcopy(prior_no_job)
        explicit_hold['history'] = [{'attempt': 1, 'jobs': [], 'artifacts': []}]
        held = run_reconcile(
            explicit_hold, context, projection, diff_info, workflow_info, fixture
        )
        self.assertTrue(held['complete'], held['gaps'])
        self.assertTrue(held['narrowing_supported'])

        gate_failure = copy.deepcopy(prior_control)
        gate_failure['run']['attempts'][0]['conclusion'] = 'failure'
        next(
            job for job in gate_failure['history'][0]['jobs']
            if job['name'] == 'Run Backend Tests'
        )['conclusion'] = 'failure'
        result = run_reconcile(
            gate_failure, context, projection, diff_info, workflow_info, fixture
        )
        self.assertTrue(any(gap['code'] == 'missing-failure-evidence'
                            for gap in result['gaps']))
        self.assertTrue(result['failures'])
        self.assertFalse(result['complete'])
        self.assertFalse(result['narrowing_supported'])

        missing_prior_shard = copy.deepcopy(prior_control)
        missing_prior_shard['history'][0]['artifacts'] = [
            entry for entry in missing_prior_shard['history'][0]['artifacts']
            if entry['name'] != 'backend-test-results-4'
        ]
        result = run_reconcile(
            missing_prior_shard, context, projection, diff_info, workflow_info, fixture
        )
        self.assertTrue(any(gap['code'] == 'missing-artifact' for gap in result['gaps']))
        self.assertFalse(result['complete'])
        self.assertFalse(result['narrowing_supported'])

        cancelled_shard = copy.deepcopy(prior_control)
        cancelled_shard['run']['attempts'][0]['conclusion'] = 'failure'
        for job in cancelled_shard['history'][0]['jobs']:
            if job['name'] == 'Run Backend Tests':
                job['conclusion'] = 'failure'
            elif job['name'] == 'Backend Tests (4/4)':
                job['conclusion'] = 'cancelled'
        cancelled_shard['history'][0]['artifacts'] = [
            entry for entry in cancelled_shard['history'][0]['artifacts']
            if entry['name'] != 'backend-test-results-4'
        ]
        result = run_reconcile(
            cancelled_shard, context, projection, diff_info, workflow_info, fixture
        )
        self.assertTrue(any(gap['code'] == 'missing-artifact' for gap in result['gaps']))
        self.assertTrue(any(gap['code'] == 'job-not-completed' for gap in result['gaps']))
        self.assertTrue(any(gap['code'] == 'missing-failure-evidence'
                            for gap in result['gaps']))
        self.assertFalse(result['complete'])
        self.assertFalse(result['narrowing_supported'])

        partial_prior = copy.deepcopy(prior_control)
        partial_prior['history'][0]['jobs'] = [
            job for job in partial_prior['history'][0]['jobs']
            if job['name'] == 'Backend Tests (1/4)'
        ]
        partial_prior['history'][0]['artifacts'] = [
            entry for entry in partial_prior['history'][0]['artifacts']
            if entry['name'] == 'backend-test-results-1'
        ]
        result = run_reconcile(
            partial_prior, context, projection, diff_info, workflow_info, fixture
        )
        gap_codes = [gap['code'] for gap in result['gaps']]
        self.assertIn('missing-artifact', gap_codes)
        self.assertIn('missing-job', gap_codes)
        self.assertFalse(result['complete'])
        self.assertFalse(result['narrowing_supported'])

        # Stream lifecycle rejects terminal-only packages and preserves attributed failures.
        outside_package = f'{MODULE}/assetpkg'
        outside_shard = impact.package_shard(outside_package)
        outside_artifact = f'backend-test-results-{outside_shard}'
        truncated = fork_manifest(fixture, manifest)
        entry = artifact_entry(truncated, outside_artifact)
        events = read_jsonl(Path(entry['path']) / f'test-results-{outside_shard}.json')
        events = [event for event in events if event.get('Package') != outside_package]
        events.append({'Action': 'pass', 'Package': outside_package})
        rewrite_artifact_file(
            truncated, outside_artifact, f'test-results-{outside_shard}.json',
            ''.join(json.dumps(event) + '\n' for event in events),
        )
        result = run_reconcile(truncated, context, projection, diff_info, workflow_info, fixture)
        self.assertIn('event-before-start', [gap['code'] for gap in result['gaps']])
        self.assertEqual(
            result['evidence']['ordinary']['package_results'][outside_package]['status'], 'invalid'
        )
        self.assertFalse(result['complete'])
        self.assertFalse(result['narrowing_supported'])

        duplicate_fail = fork_manifest(fixture, manifest)
        entry = artifact_entry(duplicate_fail, outside_artifact)
        events = read_jsonl(Path(entry['path']) / f'test-results-{outside_shard}.json')
        events.append({'Action': 'fail', 'Package': outside_package})
        rewrite_artifact_file(
            duplicate_fail, outside_artifact, f'test-results-{outside_shard}.json',
            ''.join(json.dumps(event) + '\n' for event in events),
        )
        result = run_reconcile(duplicate_fail, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'duplicate-terminal' for gap in result['gaps']))
        self.assertTrue(any(
            failure['package'] == outside_package and failure['kind'] == 'package'
            for failure in result['misses']
        ))
        self.assertFalse(result['complete'])
        self.assertFalse(result['narrowing_supported'])

        malformed_test = fork_manifest(fixture, manifest)
        entry = artifact_entry(malformed_test, outside_artifact)
        events = read_jsonl(Path(entry['path']) / f'test-results-{outside_shard}.json')
        events.insert(0, {'Action': 'fail', 'Package': outside_package, 'Test': []})
        rewrite_artifact_file(
            malformed_test, outside_artifact, f'test-results-{outside_shard}.json',
            ''.join(json.dumps(event) + '\n' for event in events),
        )
        result = run_reconcile(malformed_test, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'malformed-test' for gap in result['gaps']))
        self.assertTrue(any(
            failure['package'] == outside_package and failure['test'] is None
            for failure in result['misses']
        ))

        malformed_utf8 = fork_manifest(fixture, manifest)
        entry = artifact_entry(malformed_utf8, outside_artifact)
        events = read_jsonl(Path(entry['path']) / f'test-results-{outside_shard}.json')
        events.append({'Action': 'fail', 'Package': outside_package, 'Test': 'TestOutside'})
        payload = b'\xff\xfe\n' + ''.join(json.dumps(event) + '\n' for event in events).encode()
        rewrite_artifact_file(
            malformed_utf8, outside_artifact, f'test-results-{outside_shard}.json', payload
        )
        result = run_reconcile(malformed_utf8, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'malformed-utf8' for gap in result['gaps']))
        self.assertTrue(any(
            failure['package'] == outside_package and failure['test'] == 'TestOutside'
            for failure in result['misses']
        ))

        # Missing manifest fields fail conservatively without crashing, and
        # manifest toolchain paths never select the executable.
        for malformed_manifest in ({}, {'version': 1}):
            bad = impact.analyze(malformed_manifest, fixture.root)
            self.assertFalse(bad['complete'])
            self.assertFalse(bad['eligible'])
            self.assertTrue(bad['gaps'])
        trusted_manifest = copy.deepcopy(manifest)
        trusted_manifest['toolchain']['go'] = '/bin/false'
        direct_measure = impact.Measure()
        discovery = impact.discover(trusted_manifest, context, direct_measure)
        self.assertTrue(discovery['complete'], discovery['errors'])

        # Successful sidebar runs validate exact member names and accept known uploads.
        sidebar_base = base_module()
        sidebar_base['apps/backend/internal/task/repository/sqlite/sidebar_task_query.go'] = (
            'package sqlite\n\nfunc sidebarQuery() int { return 1 }\n'
        )
        sidebar_fixture = Fixture(self, sidebar_base, {
            'apps/backend/internal/task/repository/sqlite/sidebar_task_query.go': (
                'package sqlite\n\nfunc sidebarQuery() int { return 2 }\n'
            ),
        })
        sidebar_ordinary = sidebar_fixture.ordinary_packages()
        sidebar_jobs = make_jobs(1, sidebar_fixture.run_id)
        placeholder = next(
            index for index, job in enumerate(sidebar_jobs)
            if job['name'].startswith('Sidebar resource bounds')
        )
        sidebar_modes = ('memory-1', 'memory-2', 'memory-3', 'timing')
        next_job_id = max(job['id'] for job in sidebar_jobs) + 1
        expanded_sidebar = []
        for mode in sidebar_modes:
            expanded_sidebar.append({
                'id': next_job_id, 'run_id': sidebar_fixture.run_id, 'run_attempt': 1,
                'name': f'Sidebar resource bounds ({mode})', 'status': 'completed',
                'conclusion': 'success',
            })
            next_job_id += 1
        sidebar_jobs = sidebar_jobs[:placeholder] + expanded_sidebar + sidebar_jobs[placeholder + 1:]
        sidebar_jobs_by_name = {job['name']: job for job in sidebar_jobs}
        sidebar_artifacts = build_artifacts(
            sidebar_fixture, 1, sidebar_jobs, sidebar_ordinary
        )
        next_artifact_id = 71000
        for mode in sidebar_modes:
            sidebar_artifacts.append(write_artifact(
                sidebar_fixture.root, 1, f'sidebar-resource-evidence-{mode}',
                sidebar_jobs_by_name[f'Sidebar resource bounds ({mode})']['id'],
                {'sidebar-resource.log': f'{mode}\n'}, next_artifact_id,
            ))
            next_artifact_id += 1
        sidebar_manifest = sidebar_fixture.manifest(
            jobs=sidebar_jobs, artifacts=sidebar_artifacts
        )
        sidebar_manifest['checkout']['job_id'] = sidebar_jobs[0]['id']
        sidebar_report = impact.analyze(sidebar_manifest, sidebar_fixture.root)
        self.assertTrue(sidebar_report['complete'], sidebar_report['gaps'])
        self.assertTrue(sidebar_report['eligible'], sidebar_report['gaps'])
        self.assertEqual(sidebar_report['gaps'], [])
        self.assertEqual(sidebar_report['outcomes']['jobs']['success'], 30)
        self.assertEqual(sidebar_report['outcomes']['jobs']['justified_inapplicable'], 0)

        unrelated_sidebar = copy.deepcopy(sidebar_manifest)
        unrelated_sidebar['artifacts'].append(write_artifact(
            sidebar_fixture.root, 1, 'sidebar-resource-evidence-unknown',
            sidebar_jobs_by_name['Sidebar resource bounds (memory-1)']['id'],
            {'sidebar-resource.log': 'unknown\n'}, 72000,
        ))
        unrelated_report = impact.analyze(unrelated_sidebar, sidebar_fixture.root)
        self.assertTrue(any(gap['code'] == 'unrelated-artifact'
                            for gap in unrelated_report['gaps']))
        self.assertFalse(unrelated_report['complete'])

        # Dangling test runs (including subtests and repository streams) are incomplete.
        unfinished = fork_manifest(fixture, manifest)
        entry = artifact_entry(unfinished, outside_artifact)
        events = read_jsonl(Path(entry['path']) / f'test-results-{outside_shard}.json')
        events = [
            event for event in events
            if not (event.get('Package') == outside_package
                    and event.get('Test') == 'TestFixture'
                    and event.get('Action') == 'pass')
        ]
        rewrite_artifact_file(
            unfinished, outside_artifact, f'test-results-{outside_shard}.json',
            ''.join(json.dumps(event) + '\n' for event in events),
        )
        result = run_reconcile(unfinished, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'unfinished-test' for gap in result['gaps']))
        self.assertFalse(result['complete'])
        self.assertFalse(result['eligible'])
        self.assertFalse(result['narrowing_supported'])

        dangling_subtest = fork_manifest(fixture, manifest)
        entry = artifact_entry(dangling_subtest, outside_artifact)
        events = read_jsonl(Path(entry['path']) / f'test-results-{outside_shard}.json')
        terminal_index = next(
            index for index, event in enumerate(events)
            if event.get('Package') == outside_package and event.get('Action') == 'pass'
            and event.get('Test') is None
        )
        events.insert(terminal_index, {
            'Action': 'run', 'Package': outside_package, 'Test': 'TestFixture/sub',
        })
        rewrite_artifact_file(
            dangling_subtest, outside_artifact, f'test-results-{outside_shard}.json',
            ''.join(json.dumps(event) + '\n' for event in events),
        )
        result = run_reconcile(dangling_subtest, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'unfinished-test' for gap in result['gaps']))
        self.assertFalse(result['complete'])
        self.assertFalse(result['narrowing_supported'])

        repo_unfinished = fork_manifest(fixture, manifest)
        repo_entry = artifact_entry(repo_unfinished, 'backend-repository-1')
        stream = read_jsonl(Path(repo_entry['path']) / 'results.jsonl')
        first_test_pass = next(
            index for index, event in enumerate(stream)
            if event.get('Action') == 'pass' and event.get('Test') and '/' not in event['Test']
        )
        # Keep the run event but remove its matching pass completion.
        stream[first_test_pass] = {
            'Action': 'output', 'Package': SQLITE, 'Test': stream[first_test_pass]['Test'],
            'Output': 'dangling\n',
        }
        rewrite_artifact_file(
            repo_unfinished, 'backend-repository-1', 'results.jsonl',
            ''.join(json.dumps(event) + '\n' for event in stream),
        )
        result = run_reconcile(repo_unfinished, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(any(gap['code'] == 'unfinished-test' for gap in result['gaps']))
        self.assertFalse(result['complete'])
        self.assertFalse(result['narrowing_supported'])

        # Metadata conclusions and counts must agree with recorded evidence.
        missing_conclusion = copy.deepcopy(manifest)
        missing_conclusion['run'].pop('conclusion', None)
        missing_conclusion['run']['attempts'][0].pop('conclusion', None)
        result = run_reconcile(
            missing_conclusion, context, projection, diff_info, workflow_info, fixture
        )
        self.assertTrue(any(gap['code'] == 'missing-conclusion' for gap in result['gaps']))
        self.assertFalse(result['complete'])
        self.assertFalse(result['eligible'])
        self.assertFalse(result['narrowing_supported'])

        empty_history = copy.deepcopy(prior_failure)
        empty_history['run']['attempts'][0] = {
            'attempt': 1, 'status': 'completed', 'conclusion': 'cancelled',
            'job_count': 10, 'head_sha': fixture.head, 'event': 'pull_request',
        }
        empty_history['history'] = [{'attempt': 1, 'jobs': [], 'artifacts': []}]
        result = run_reconcile(
            empty_history, context, projection, diff_info, workflow_info, fixture
        )
        self.assertTrue(any(gap['code'] == 'unsupported-attempt' for gap in result['gaps']))
        self.assertTrue(any(gap['code'] in ('missing-attempt-evidence', 'inconsistent-attempt-metadata')
                            for gap in result['gaps']))
        self.assertFalse(result['complete'])
        self.assertFalse(result['narrowing_supported'])

        contradiction = copy.deepcopy(prior_failure)
        contradiction['run']['attempts'][0] = {
            'attempt': 1, 'status': 'completed', 'conclusion': 'action_required',
            'job_count': 8, 'job_ids': [], 'head_sha': fixture.head, 'event': 'pull_request',
        }
        result = run_reconcile(
            contradiction, context, projection, diff_info, workflow_info, fixture
        )
        self.assertTrue(any(gap['code'] == 'inconsistent-attempt-metadata'
                            for gap in result['gaps']))
        self.assertFalse(result['complete'])
        self.assertFalse(result['narrowing_supported'])

        empty_success_history = copy.deepcopy(prior_failure)
        empty_success_history['history'] = [{'attempt': 1, 'jobs': [], 'artifacts': []}]
        # Make the selected attempt clean so only the empty prior history is wrong.
        empty_success_history['run']['attempts'][0]['conclusion'] = 'success'
        result = run_reconcile(
            empty_success_history, context, projection, diff_info, workflow_info, fixture
        )
        self.assertTrue(any(gap['code'] == 'missing-attempt-evidence' for gap in result['gaps']))
        self.assertFalse(result['complete'])

        # Malformed SQLite selection inventories fail conservatively without TypeErrors.
        for field, bad_value in (('inventory', []), ('inventory', 123),
                                 ('selected', []), ('selected', 123)):
            with self.subTest(field=field, value=bad_value):
                malformed_repo = fork_manifest(fixture, manifest)
                repo_entry = artifact_entry(malformed_repo, 'backend-repository-1')
                selection = json.loads((Path(repo_entry['path']) / 'selection.json').read_text())
                selection[field][0] = bad_value
                rewrite_artifact_file(
                    malformed_repo, 'backend-repository-1', 'selection.json',
                    json.dumps(selection, indent=2) + '\n',
                )
                result = run_reconcile(
                    malformed_repo, context, projection, diff_info, workflow_info, fixture
                )
                self.assertTrue(any(gap['code'] == 'invalid-selection'
                                    for gap in result['gaps']))
                self.assertFalse(result['complete'])
                self.assertFalse(result['narrowing_supported'])

        # Fresh complete evidence restores the comparison.
        restored = run_reconcile(manifest, context, projection, diff_info, workflow_info, fixture)
        self.assertTrue(restored['complete'])
        self.assertTrue(restored['eligible'])
        self.assertEqual(restored['gaps'], [])


if __name__ == '__main__':
    unittest.main()
