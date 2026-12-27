"""PR impact contract, including the actual Git merge candidate."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))
from git_fixture import git_fixture_env

POLICY = '.github/scripts/ci-impact.json'
LEAF = 'apps/web/components/settings/system/storage/storage-run-summary.ts'
SHARED = 'apps/web/components/settings/settings-control.ts'


class ImpactTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = Path(tmp.name)
        self.env = git_fixture_env()
        self.env.pop('GITHUB_OUTPUT', None)
        self.env.pop('GITHUB_STEP_SUMMARY', None)
        self.git('init', '-q')
        self.git('config', 'user.name', 'Fixture')
        self.git('config', 'user.email', 'test@example.org')
        self.write(POLICY, (ROOT / POLICY).read_text())
        self.write(LEAF, 'original')
        self.write(SHARED, 'shared')
        self.base = self.commit()

    def git(self, *args):
        return subprocess.check_output(['git', *args], cwd=self.repo, env=self.env).decode().strip()

    def write(self, name, data):
        file = self.repo / name
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(data)

    def commit(self):
        self.git('add', '.')
        self.git('commit', '-qm', 'change')
        return self.git('rev-parse', 'HEAD')

    def check(self, event='pull_request', force='', draft=False, mismatch=False):
        head = self.git('rev-parse', 'HEAD')
        merge = self.git('commit-tree', 'HEAD^{tree}', '-p', self.base, '-p', head, '-m', 'test')
        payload = self.repo / '.git/event'
        payload.write_text(json.dumps({'pull_request': {'base': {'sha': self.base},
            'head': {'sha': self.base if mismatch else head}, 'draft': draft}}))
        env = dict(self.env, GITHUB_EVENT_NAME=event, GITHUB_EVENT_PATH=str(payload),
                   GITHUB_SHA=merge, KANDEV_CI_FORCE_FULL=force)
        return json.loads(subprocess.check_output([sys.executable, ROOT / '.github/scripts/ci-impact.py'],
                                                  cwd=self.repo, env=env))

    # @covers AC-PLATFORM-CI-PERFORMANCE-013.1
    def test_candidate_union(self):
        self.write(LEAF, 'changed')
        self.commit()
        for draft in (True, False):
            plan = self.check(draft=draft)
            self.assertEqual(plan['mode'], 'shadow')
            self.assertEqual(plan['paths'], [LEAF])
        self.write('docs/plans/pilot/plan.md','evidence')
        self.commit()
        self.assertEqual(self.check()['mode'], 'shadow')
        self.assertEqual(self.check(force='true')['mode'], 'full')
        self.assertEqual(self.check(mismatch=True)['mode'], 'full')
        self.write(SHARED, 'shared edit')
        self.commit()
        self.write(LEAF, 'second edit')
        self.commit()
        self.assertEqual(self.check()['mode'], 'full')

    def test_base_policy_limits_promotion(self):
        config = json.loads((ROOT / POLICY).read_bytes())
        config['mode'] = 'selected'
        other = LEAF.replace('storage-run-summary', 'storage-other')
        self.write(other, 'initial')
        self.write(POLICY, json.dumps(config))
        self.base = self.commit()
        self.write(LEAF, 'isolated')
        self.commit()
        self.assertEqual(self.check()['mode'], 'selected')
        self.write(other, 'broader')
        self.commit()
        self.assertEqual(self.check()['mode'], 'shadow')

    def test_full_fallback(self):
        self.write(LEAF, 'new')
        self.commit()
        for event in ('push', 'merge_group', 'workflow_dispatch'):
            self.assertEqual(self.check(event)['mode'], 'full')
        self.write(POLICY, '{}')
        self.commit()
        self.assertEqual(self.check()['mode'], 'full')
        self.git('checkout', self.base, '--', POLICY)
        self.git('mv', SHARED, LEAF + 'x')
        self.commit()
        self.assertEqual(self.check()['mode'], 'full')


if __name__ == '__main__':
    unittest.main()
