import importlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

shadow = importlib.import_module('ci-shadow')


class ShadowTests(unittest.TestCase):
    def test_shadow_miss(self):
        tests = [dict(project='chromium', file=x, testId=x, outcome='expected') for x in ('a','b')]
        catalog = [dict(t) for t in tests]
        self.assertTrue(shadow.compare(catalog, tests, ['a'])['complete'])
        for verdict in ('flaky', 'unexpected', 'skipped'):
            tests[1]['outcome'] = verdict
            self.assertFalse(shadow.compare(catalog, tests, ['a'])['eligible'])
        self.assertFalse(shadow.compare(catalog, tests[:1], ['a'])['complete'])
        self.assertFalse(shadow.compare(catalog, tests + tests, ['a'])['complete'])

    def test_declared_skip(self):
        tests = [dict(project='chromium', file=x, testId=x, outcome='expected') for x in ('a', 'b')]
        catalog = [dict(t) for t in tests]
        tests[1].update(outcome='skipped', expectedStatus='skipped', statuses=['skipped'])
        for files in (['a'], ['a', 'b']):
            result = shadow.compare(catalog, tests, files)
            self.assertTrue(result['eligible'])
            self.assertEqual(result['intentional_skips'], [('chromium', 'b', 'b')])
            self.assertEqual(result['excluded_failures'], [])
        for statuses in (['interrupted'], ['failed', 'skipped'], [], ['unknown']):
            tests[1]['statuses'] = statuses
            self.assertFalse(shadow.compare(catalog, tests, ['a'])['complete'])

    @unittest.skipUnless(Path('apps/web/node_modules/typescript').exists(), 'requires web dependencies')
    def test_configured_leaves(self):
        policy = json.loads(Path('.github/scripts/ci-impact.json').read_text())
        with patch.dict(os.environ, GITHUB_SHA='HEAD'):
            for leaf in policy['leaves']:
                with self.subTest(leaf=leaf):
                    plan = shadow.resolve(dict(mode='shadow', version=1, base='HEAD', merge='HEAD',
                                               reason='storage', paths=[leaf]))
                    self.assertEqual(plan['mode'], 'shadow', plan)
                    self.assertIn(leaf.removeprefix('apps/web/'), plan['consumers'])

    def test_report_requires_successful_processing(self):
        script = Path(shadow.__file__).resolve()
        source = dict(sha='abc', runId='1', runAttempt='1')
        case = dict(project='chromium', file='a', testId='t')
        with tempfile.TemporaryDirectory() as work:
            manifests = Path(work, 'e2e-manifests')
            manifests.mkdir()
            results = Path(work, 'apps/web/e2e')
            results.mkdir(parents=True)
            proposal = dict(impact=dict(merge='abc', policy='p'), count=1, dockerCount=1, files=['a'])
            (manifests / 'proposal.json').write_text(json.dumps(proposal))
            (manifests / 'native-catalog.json').write_text(json.dumps(dict(source=source, cases=[case])))
            (results / 'retry-summary.json').write_text(json.dumps(dict(tests=[dict(case, outcome='expected')])))
            for success in ('true', 'false'):
                env = dict(os.environ, GITHUB_SHA='abc', GITHUB_RUN_ID='1', ALL_SUCCESS=success,
                           KANDEV_E2E_CATALOG_PRODUCER_ATTEMPT='1', KANDEV_E2E_SELECTION='',
                           GITHUB_STEP_SUMMARY=str(Path(work, 'summary')))
                subprocess.run([sys.executable, script, 'report'], cwd=work, env=env, check=True)
                report = json.loads((results / 'impact-report.json').read_text())
                self.assertTrue(report['complete'])
                self.assertEqual(report['eligible'], success == 'true')

    def test_shadow_workflow(self):
        for suite in ['frontend','backend','e2e']:
            workflow = (Path(__file__).parents[1]/'workflows'/f'{suite}-tests.yml').read_text()
            self.assertIn('ci-impact.py', workflow)
            self.assertNotIn('pull_request.draft', workflow)
        compare = workflow.index('Compare proposed selection')
        self.assertLess(workflow.index('Merge reports'), compare)
        self.assertLess(workflow.index('Verify required jobs and evidence'), compare)
        self.assertLess(compare, workflow.index('Upload timing diagnostics bundle'))
        self.assertIn("job.status == 'success'", workflow[compare:])
        self.assertEqual(shadow.refine({'mode':'shadow'}, ['src/app-error-boundary.test.tsx.extra'])['mode'], 'full')
        self.assertEqual(shadow.refine({'mode':'shadow'}, ['src/app-shell.tsx'])['mode'], 'shadow')
        self.assertEqual(shadow.refine({'mode':'selected'}, None)['mode'], 'full')


if __name__ == '__main__':
    unittest.main()
