import importlib.util
import json
from pathlib import Path
import subprocess
import unittest
from unittest import mock

HERE = Path(__file__).parent
SPEC = importlib.util.spec_from_file_location('nightly_report', HERE / 'nightly-report.py')
module = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(module)


def env(**results):
    return {'GITHUB_REPOSITORY': 'o/r', 'GITHUB_RUN_ID': '7', 'GITHUB_RUN_ATTEMPT': '1',
            'GITHUB_SERVER_URL': 'https://github.test', 'GITHUB_SHA': 'abc',
            'NEEDS': json.dumps({name: {'result': result} for name, result in results.items()})}


class ReportTest(unittest.TestCase):
    def run_report(self, needs, issues='[]', jobs='- [unit](url)\n'):
        calls = []

        def gh(*args):
            calls.append(args)
            if args[0] == 'api':
                if isinstance(jobs, Exception):
                    raise jobs
                return jobs
            return issues if args[:2] == ('issue', 'list') else ''

        with mock.patch.object(module, 'gh', gh):
            module.report(needs)
        return [call for call in calls if call[0] != 'api' and call[:2] != ('issue', 'list')]

    def test_first_failure_opens_an_issue(self):
        writes = self.run_report(env(backend='failure', e2e='success'))
        self.assertEqual([call[:2] for call in writes], [('label', 'create'), ('issue', 'create')])
        self.assertIn('Failed suites: backend.', writes[-1][-1])
        self.assertIn('- [unit](url)', writes[-1][-1])

    def test_later_failure_comments_on_the_open_issue(self):
        writes = self.run_report(env(backend='skipped'), issues='[{"number": 4}]')
        self.assertEqual([call[:3] for call in writes], [('issue', 'comment', '4')])

    def test_pass_comments_but_never_closes(self):
        writes = self.run_report(env(backend='success'), issues='[{"number": 4}]')
        self.assertEqual([call[:3] for call in writes], [('issue', 'comment', '4')])
        self.assertIn('passed', writes[0][-1])

    def test_pass_without_an_issue_writes_nothing(self):
        self.assertEqual(self.run_report(env(backend='success')), [])

    def test_issue_opens_when_jobs_cannot_be_listed(self):
        writes = self.run_report(env(sso='cancelled'), jobs=subprocess.CalledProcessError(1, 'gh'))
        self.assertEqual(writes[-1][:2], ('issue', 'create'))


if __name__ == '__main__':
    unittest.main()
