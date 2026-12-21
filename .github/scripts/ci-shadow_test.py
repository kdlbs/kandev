import importlib
from pathlib import Path
import unittest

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

    def test_shadow_workflow(self):
        for suite in ['frontend','backend','e2e']:
            workflow = (Path(__file__).parents[1]/'workflows'/f'{suite}-tests.yml').read_text()
            self.assertIn('ci-impact.py', workflow)
            self.assertNotIn('pull_request.draft', workflow)
        self.assertIn('ci-shadow.py', workflow)
        self.assertEqual(shadow.refine({'mode':'shadow'}, ['src/app-shell.tsx'])['mode'], 'shadow')
        self.assertEqual(shadow.refine({'mode':'selected'}, None)['mode'], 'full')


if __name__ == '__main__':
    unittest.main()
