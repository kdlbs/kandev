"""Refine a proposed storage selection and reconcile it with native CI evidence."""
import importlib
import json
import os
from pathlib import Path
import subprocess
import sys


def refine(plan, consumers):
    # Storage settings enter the SPA through the settings route. A new owner
    # requires a fresh audit before selecting fewer journeys.
    allowed = ('components/settings/system/storage/', 'components/settings/system/storage-settings.',
               'src/settings-routes.', 'src/spa-routes.', 'src/spa-top-level-routes.',
               'src/app-shell.', 'src/main.', 'src/spa-routing.', 'app/coordinator/copilot/',
               'app/settings/executor/new/')
    # This test imports the SPA entry point. Keep the exception exact.
    if not consumers or any(p != 'src/app-error-boundary.test.tsx' and not p.startswith(allowed)
                            for p in consumers):
        return dict(plan, mode='full', reason='unverified-consumers')
    return dict(plan, consumers=consumers)


def resolve(plan):
    if plan['mode'] == 'full':
        return plan
    try:
        if plan['merge'] != os.environ['GITHUB_SHA'] or plan['version'] != 1:
            raise ValueError('unexpected candidate')
        previous = {}
        for path in plan['paths']:
            previous[path.removeprefix('apps/web/')] = subprocess.check_output(
                ['git', 'show', plan['base']+':'+path], text=True, timeout=10)
        result = subprocess.run(['node', '.github/scripts/ci-web-dependencies.mjs'],
            input=json.dumps({'paths': sorted(previous), 'previous': previous}),
            text=True, capture_output=True, check=True, timeout=60)
        return refine(plan, json.loads(result.stdout))
    except (KeyError, TypeError, OSError, ValueError, subprocess.SubprocessError):
        return dict(plan, mode='full', reason='incomplete-graph')


def compare(catalog, tests, files):
    def identity(case):
        return case['project'], case['file'], case['testId']
    expected = {identity(case) for case in catalog}
    observed = {identity(case) for case in tests}
    # Playwright also calls interrupted and never-run cases "skipped".
    def intentional_skip(case):
        return (case['outcome'] == 'skipped' and case.get('expectedStatus') == 'skipped'
                and case.get('statuses') == ['skipped'])

    skipped = [identity(t) for t in tests if intentional_skip(t)]
    complete = bool(expected and files and len(expected) == len(catalog) == len(tests)
                    and expected == observed and all(
                        t['outcome'] in ('expected', 'unexpected', 'flaky') or intentional_skip(t)
                        for t in tests))
    misses = [identity(t) for t in tests if t['file'] not in files
              and t['outcome'] != 'expected' and not intentional_skip(t)]
    return dict(complete=complete, eligible=complete and not misses, intentional_skips=skipped,
                selected=sum(t['file'] in files for t in tests), total=len(catalog),
                excluded_failures=misses)


def allocation(count, containers, run, burst, percent, standard):
    if not 1 <= count <= 28 or not 1 <= containers <= 6:
        raise ValueError('invalid cohort size')
    runner = importlib.import_module('runner-plan')
    family = dict(name='e2e', tier='standard', instances=[dict(shard=i+1) for i in range(count)])
    result = runner.build_plan(workflow='e2e', run_id=run, families=[family], burst=burst,
                               percent=percent, light_label='', standard_label=standard)
    return dict(result.plan, docker=list(range(1, containers+1)))


def verify(proposal, catalog, identity, tests, shards):
    if catalog['source'] != identity or proposal['impact']['merge'] != identity['sha']:
        raise ValueError('stale comparison inventory')
    selected = [case for case in catalog['cases'] if case['file'] in proposal['files']]
    keys = ('project', 'file', 'testId')
    def ids(rows):
        return sorted(tuple(item[key] for key in keys) for item in rows)
    if not selected or ids(selected) != ids(tests):
        raise ValueError('selected test inventory mismatch')
    expected = [(cohort, i+1, count, 0) for cohort, count in
                [('containers', proposal['dockerCount']), ('normal', proposal['count'])]
                for i in range(count)]
    actual = sorted((s['cohort'], s['shard'], s['shardCount'], s['exitCode']) for s in shards)
    if actual != expected:
        raise ValueError('incomplete or failed shard evidence')


def schedule():
    plan = json.loads(os.environ['DECISION'])
    count = int(os.environ['NORMAL_COUNT'])
    containers = int(os.environ['DOCKER_COUNT'])
    if plan['mode'] != 'selected' and (count, containers) != (28, 6):
        raise ValueError('unexpected reduced matrix')
    config = allocation(count, containers, os.environ['GITHUB_RUN_ID'],
                        os.getenv('BURST'), os.getenv('PERCENT'), os.getenv('STANDARD', ''))
    with open(os.environ['GITHUB_OUTPUT'], 'a') as out:
        print('allocation='+json.dumps(config, separators=(',', ':')), file=out)
        if plan['mode'] == 'selected':
            if plan['reason'] != 'storage' or plan['merge'] != os.environ['GITHUB_SHA']:
                raise ValueError('invalid storage plan')
            print('selection='+json.dumps(plan, separators=(',', ':')), file=out)
    with open(os.environ['GITHUB_STEP_SUMMARY'], 'a') as out:
        print(f"E2E mode {plan['mode']} ({plan['reason']}). Scheduled {count} browser "
              f"and {containers} container shards.", file=out)


def report():
    directory = Path('e2e-manifests')
    proposal = directory / 'proposal.json'
    if not proposal.exists():
        if os.getenv('KANDEV_E2E_SELECTION'):
            raise ValueError('missing selected inventory')
        return
    proposed = json.loads(proposal.read_text())
    source = json.loads((directory / 'native-catalog.json').read_text())
    plan = proposed['impact']
    if (source['source'] != {'sha': os.environ['GITHUB_SHA'], 'runId': os.environ['GITHUB_RUN_ID'],
                             'runAttempt': os.environ['KANDEV_E2E_CATALOG_PRODUCER_ATTEMPT']}
            or plan['merge'] != os.environ['GITHUB_SHA']):
        raise ValueError('stale comparison inventory')
    summary = Path('apps/web/e2e/retry-summary.json')
    evidence = json.loads(summary.read_text()) if summary.exists() else {}
    tests = evidence.get('tests', [])
    if os.getenv('KANDEV_E2E_SELECTION'):
        if plan != json.loads(os.environ['KANDEV_E2E_SELECTION']):
            raise ValueError('mismatched plan')
        verify(proposed, source, source['source'], tests, evidence['shards'])
        return
    result = compare(source['cases'], tests, proposed['files'])
    result.update(source=source['source'], policy=plan['policy'],
                  projected_jobs=proposed['count'] + proposed['dockerCount'])
    result['eligible'] &= os.environ.get('ALL_SUCCESS') == 'true'
    Path('apps/web/e2e/impact-report.json').write_text(json.dumps(result, indent=2))
    with open(os.environ['GITHUB_STEP_SUMMARY'], 'a') as out:
        print('### Storage impact comparison', file=out)
        print(f"Projected {result['selected']} of {result['total']} native cases across "
              f"{result['projected_jobs']} shards. Excluded adverse outcomes "
              f"{len(result['excluded_failures'])}. Declared skips: {len(result['intentional_skips'])}. "
              f"Complete and clean: {result['eligible']}. "
              "Full verification retained. See impact-report.json for details.", file=out)


if __name__ == '__main__':
    if sys.argv[1] == 'schedule':
        schedule()
    elif sys.argv[1] == 'report':
        report()
    elif sys.argv[1] == 'resolve':
        decision = resolve(json.loads(os.environ['CANDIDATE']))
        with open(os.environ['GITHUB_OUTPUT'], 'a') as output:
            print('impact='+json.dumps(decision, separators=(',', ':')), file=output)
        print('E2E decision:', decision['mode'], decision['reason'])
