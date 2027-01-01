import importlib.util
from pathlib import Path
import tempfile
import unittest

HERE = Path(__file__).parent
SPEC = importlib.util.spec_from_file_location('ci_coverage_check', HERE / 'ci-coverage-check.py')
module = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(module)


class CoverageTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.root = Path(directory.name)
        self.config('chromium', 'containers')
        self.write(module.PLANNER, 'const allowedProjects = new Set(\n  cohort === "containers"\n'
                                   '    ? ["containers"]\n    : ["chromium"],\n);\n')
        self.discover('chromium', 'containers')
        self.write('.github/workflows/backend-tests.yml',
                   '  POSTGRES_PACKAGES=(\n    ./internal/listed\n  )\n')
        self.write('apps/backend/internal/listed/a_test.go', 'testutil.PostgresDSNFromEnv(t)')

    def write(self, path, text):
        target = self.root / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)

    def config(self, *names):
        self.write(module.CONFIG, ''.join(f'      name: "{name}",\n' for name in names))

    def discover(self, *names):
        self.write(module.DISCOVERY, ''.join(f'"--project={name}",\n' for name in names))

    def check(self, projects=None, packages=None, named=None):
        return module.check(self.root, named or {}, projects or {}, packages or {})

    def test_covered_tree_passes(self):
        self.assertEqual(self.check(), [])

    def test_unplanned_project_needs_an_exclusion(self):
        self.config('chromium', 'containers', 'tablet')
        self.assertIn('tablet', self.check()[0])
        self.assertEqual(self.check(projects={'tablet': 'reason'}), [])

    def test_planned_project_must_also_be_discovered(self):
        self.discover('containers')
        self.assertIn('chromium', self.check()[0])

    def test_exclusion_needs_a_reason(self):
        self.config('chromium', 'containers', 'tablet')
        self.assertIn('reason', self.check(projects={'tablet': ' '})[0])

    def test_named_project_needs_its_workflow_command(self):
        self.config('chromium', 'containers', 'smoke')
        named = {'smoke': ('e2e.yml', '--project=smoke')}
        self.write('.github/workflows/e2e.yml', 'run: --project=smoke')
        self.assertEqual(self.check(named=named), [])
        self.write('.github/workflows/e2e.yml', 'run: nothing')
        self.assertIn('no longer contains', self.check(named=named)[0])

    def test_unlisted_postgres_package_needs_an_exclusion(self):
        self.write('apps/backend/internal/new/a_test.go', 'os.Getenv("KANDEV_TEST_POSTGRES_DSN")')
        self.write('apps/backend/internal/new/testdata/b_test.go', 'PostgresDSNFromEnv(')
        self.assertEqual(len(self.check()), 1)
        self.assertEqual(self.check(packages={'./internal/new': 'reason'}), [])

    def test_stale_exclusions_fail(self):
        errors = self.check(projects={'chromium': 'old'}, packages={'./internal/listed': 'old'})
        self.assertEqual(len(errors), 2)

    def test_repository_passes(self):
        self.assertEqual(module.check(), [])


if __name__ == '__main__':
    unittest.main()
