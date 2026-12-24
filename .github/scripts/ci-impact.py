"""Plan cumulative PR impact. An unknown input never narrows a workflow."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess

POLICY = '.github/scripts/ci-impact.json'


def git(*args):
    return subprocess.run(['git', *args], check=True, capture_output=True, timeout=30).stdout


def candidate():
    full = {'version': 1, 'mode': 'full'}
    if os.environ.get('GITHUB_EVENT_NAME') != 'pull_request':
        return dict(full, reason='integration-event')
    if os.getenv('KANDEV_CI_FORCE_FULL', '') not in ('', 'false'):
        return dict(full, reason='operator-override')

    pr = json.loads(Path(os.environ['GITHUB_EVENT_PATH']).read_bytes())['pull_request']
    base, head, merge = pr['base']['sha'], pr['head']['sha'], os.environ['GITHUB_SHA']
    if not all(re.fullmatch('[a-f0-9]{40}', sha) for sha in (base, head, merge)):
        return dict(full, reason='invalid-revision')
    parents = git('show', '-s', '--format=%P', merge).decode().split()
    if parents != [base, head]:
        return dict(full, reason='unverified-parents')
    full.update(base=base, head=head, merge=merge, tree=git('rev-parse', merge+'^{tree}').decode().strip())
    data = git('diff', '--raw', '-z', '--no-abbrev', '--no-renames', '--no-ext-diff',
               '--no-textconv', base, merge, '--').decode().split('\0')
    if data.pop() or not data or len(data) % 2:
        return dict(full, reason='unknown-diff')

    # Audit both ends of a move as delete/add. Plan records often accompany
    # a code change and never participate in the application build.
    paths = []
    for header, path in zip(data[::2], data[1::2]):
        if (re.fullmatch(r'docs/(plans|specs|decisions)/[^\x00-\x1f]+\.md', path)
                and re.fullmatch(r':(?:100644|000000) (?:100644|000000) [a-f0-9]{40} [a-f0-9]{40} [AMD]', header)):
            continue
        if not re.fullmatch(r':100644 100644 [a-f0-9]{40} [a-f0-9]{40} M', header):
            return dict(full, reason='structural-change')
        paths.append(path)
    if not paths:
        return dict(full, reason='no-application-change')
    if len(paths) <= 32 and all(re.fullmatch(r'apps/backend/[a-zA-Z0-9_./-]+\.go', p) for p in paths):
        return dict(full, reason='go-shadow', paths=paths)
    raw = git('show', base+':'+POLICY)
    policy = json.loads(raw)
    if (policy['version'] != 1 or policy['mode'] not in ('shadow', 'selected')
            or policy['rule'] != 'storage' or not isinstance(policy['leaves'], list)
            or not isinstance(policy['smoke'], list) or not policy['smoke']):
        return dict(full, reason='unknown-policy')
    if not all(re.fullmatch(r'apps/web/components/settings/system/storage/[a-z0-9.-]+\.tsx?', p)
               for p in paths):
        return dict(full, reason='shared-or-unmapped')
    # Collect shadow observations across the area. Promotion applies only to
    # the explicit reviewed leaf list and never to its siblings.
    mode = policy['mode'] if set(paths) <= set(policy['leaves']) else 'shadow'
    return dict(full, mode=mode, paths=paths, reason=policy['rule'],
                smoke=policy['smoke'], policy=hashlib.sha256(raw).hexdigest())


if __name__ == '__main__':
    try:
        plan = candidate()
    except (ValueError, KeyError, TypeError, OSError, subprocess.SubprocessError):
        plan = {'version': 1, 'mode': 'full', 'reason': 'unavailable-inputs'}
    encoded = json.dumps(plan, sort_keys=True, separators=(',', ':'))
    print(encoded)
    if summary := os.getenv('GITHUB_STEP_SUMMARY'):
        with open(summary, 'a', encoding='utf8') as stream:
            print(f"CI impact: {plan['mode']} ({plan['reason']}). Unit and static gates retained.", file=stream)
    if output := os.getenv('GITHUB_OUTPUT'):
        with open(output, 'a', encoding='utf8') as stream:
            print('impact='+encoded, file=stream)
