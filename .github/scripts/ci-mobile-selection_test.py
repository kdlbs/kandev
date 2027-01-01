"""Backend-only pull requests are the only candidates that skip mobile E2E."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / 'scripts'))
from git_fixture import git_fixture_env

SCRIPT = ROOT / '.github/scripts/ci-mobile-selection.py'
SOURCE = 'apps/backend/internal/db/db.go'


class MobileSelectionTests(unittest.TestCase):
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
        self.write(SOURCE)
        self.base = self.commit()

    def git(self, *args):
        return subprocess.check_output(['git', *args], cwd=self.repo, env=self.env).decode().strip()

    def write(self, name, data='original'):
        file = self.repo / name
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(data)

    def commit(self):
        self.git('add', '-A')
        self.git('commit', '-qm', 'change', '--allow-empty')
        return self.git('rev-parse', 'HEAD')

    def select(self, *paths, event='pull_request', force='', head=None):
        self.git('reset', '-q', '--hard', self.base)
        for path in paths:
            self.write(path, 'changed')
        actual = self.commit()
        merge = self.git('commit-tree', 'HEAD^{tree}', '-p', self.base, '-p', actual, '-m', 'merge')
        payload = self.repo / '.git/event'
        payload.write_text(json.dumps({'pull_request': {'base': {'sha': self.base},
                                                        'head': {'sha': head or actual}}}))
        env = dict(self.env, GITHUB_EVENT_NAME=event, GITHUB_EVENT_PATH=str(payload),
                   GITHUB_SHA=merge, KANDEV_CI_FORCE_FULL=force)
        output = self.repo / '.git/output'
        output.write_text('')
        env['GITHUB_OUTPUT'] = str(output)
        subprocess.run([sys.executable, str(SCRIPT)], cwd=self.repo, env=env, check=True,
                       capture_output=True)
        return output.read_text().strip()

    def test_backend_change_with_records_skips_mobile(self):
        self.assertEqual(self.select(SOURCE, 'apps/backend/internal/db/db_test.go',
                                     'docs/public/testing.md', '.changelog/pr-1.json',
                                     'apps/web/AGENTS.md', 'pluginsdk/client.go',
                                     'scripts/pluginsdk/build.sh'), 'mobile=skip')

    def test_anything_else_keeps_mobile(self):
        for paths in ((SOURCE, 'apps/web/components/a.tsx'),
                      (SOURCE, 'apps/web/e2e/tests/chat/a.spec.ts'),
                      (SOURCE, '.github/workflows/e2e-tests.yml'),
                      (SOURCE, 'Makefile'),
                      ('apps/backend/internal/db/db_test.go',),
                      ('docs/public/testing.md',),
                      ()):
            with self.subTest(paths=paths):
                self.assertEqual(self.select(*paths), 'mobile=run')

    def test_other_events_overrides_and_unverified_candidates_keep_mobile(self):
        for options in ({'event': 'push'}, {'event': 'merge_group'}, {'force': 'true'},
                        {'head': 'a' * 40}):
            with self.subTest(options=options):
                self.assertEqual(self.select(SOURCE, **options), 'mobile=run')


if __name__ == '__main__':
    unittest.main()
