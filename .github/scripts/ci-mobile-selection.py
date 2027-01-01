"""Skip mobile E2E only for a verified backend-only pull request."""
import json
import os
from pathlib import Path
import re
import subprocess

# Paths that cannot change what a phone renders when they accompany backend code.
NEUTRAL = re.compile(r'(apps/backend|pluginsdk|scripts/pluginsdk|docs|\.changelog)/|.*\.md$')
SOURCE = re.compile(r'apps/backend/.*(?<!_test)\.go$')


def git(*args):
    return subprocess.run(['git', *args], check=True, capture_output=True, timeout=30,
                          text=True).stdout


def backend_only():
    if (os.environ.get('GITHUB_EVENT_NAME') != 'pull_request'
            or os.getenv('KANDEV_CI_FORCE_FULL', '') not in ('', 'false')):
        return False
    pr = json.loads(Path(os.environ['GITHUB_EVENT_PATH']).read_bytes())['pull_request']
    base, head, merge = pr['base']['sha'], pr['head']['sha'], os.environ['GITHUB_SHA']
    if git('show', '-s', '--format=%P', merge).split() != [base, head]:
        return False
    paths = git('diff', '--name-only', '-z', '--no-renames', base, merge, '--').split('\0')[:-1]
    return (any(SOURCE.match(path) for path in paths)
            and all(NEUTRAL.match(path) for path in paths))


if __name__ == '__main__':
    try:
        mobile = 'skip' if backend_only() else 'run'
    except (ValueError, KeyError, TypeError, OSError, subprocess.SubprocessError):
        mobile = 'run'
    print(f'mobile={mobile}')
    if summary := os.getenv('GITHUB_STEP_SUMMARY'):
        with open(summary, 'a', encoding='utf8') as stream:
            print(f'Mobile E2E: {mobile}.', file=stream)
    if output := os.getenv('GITHUB_OUTPUT'):
        with open(output, 'a', encoding='utf8') as stream:
            print(f'mobile={mobile}', file=stream)
