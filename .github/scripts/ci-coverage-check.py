"""Fail when a Playwright project or a Postgres test package silently drops out of CI."""
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[2]
WORKFLOWS = '.github/workflows'
CONFIG = 'apps/web/e2e/playwright.config.ts'
PLANNER = 'apps/web/e2e/scripts/plan-shards.ts'
DISCOVERY = 'apps/web/e2e/scripts/native-catalog.ts'
BACKEND = 'apps/backend'

# Projects that a workflow names itself instead of taking from the shard planner.
NAMED_PROJECTS = {
    'kubernetes-compat': ('e2e-tests.yml', '--project=kubernetes-compat'),
    'upgrade-desktop': ('upgrade-regression.yml', 'project: upgrade-desktop'),
    'upgrade-mobile': ('upgrade-regression.yml', 'project: upgrade-mobile'),
}

# Projects that CI does not run in full.
EXCLUDED_PROJECTS = {
    'auth': 'Only team-sso.spec.ts runs, in the SSO workflow. The other auth specs do not run in CI.',
}

NOT_REVIEWED = 'Postgres cases do not run in CI. Recorded as a gap when this check was added.'
EXCLUDED_PACKAGES = {
    **{f'./internal/{name}': NOT_REVIEWED for name in (
        'auth', 'auth/store', 'costs/reconcile', 'db/dialect', 'integrations/alertsource',
        'integrations/workspacescope', 'launcher', 'office/routines', 'office/routingmigration',
        'orchestrator', 'orgunit', 'runs/repository/sqlite', 'sshconnections', 'task/handlers',
        'task/repository/plancommenttx', 'task/service', 'workflow/models')},
    './internal/testutil': 'Tests of the Postgres test helpers themselves.',
}

POSTGRES_USE = re.compile(
    r'KANDEV_TEST_POSTGRES_DSN|PostgresDSNFromEnv\(|Open(?:Isolated|RepeatableRead)?Postgres\(')


def config_projects(root):
    return set(re.findall(r'^ +name: "([^"]+)",$', (root / CONFIG).read_text(), re.M))


def planned_projects(root):
    text = (root / PLANNER).read_text()
    block = re.search(r'const allowedProjects = new Set\((.*?)\);', text, re.S)
    if not block:
        raise ValueError(f'cannot find allowedProjects in {PLANNER}')
    # Skip the `cohort === "containers"` condition; only the two lists count.
    return set(re.findall(r'"([^"]+)"', block[1].split('?', 1)[-1]))


def discovered_projects(root):
    return set(re.findall(r'"--project=([^"]+)"', (root / DISCOVERY).read_text()))


def postgres_packages(root):
    backend = root / BACKEND
    used = set()
    for path in backend.rglob('*_test.go'):
        relative = path.relative_to(backend)
        if 'testdata' not in relative.parts and POSTGRES_USE.search(path.read_text()):
            used.add(f'./{relative.parent.as_posix()}')
    return used


def listed_packages(root):
    text = (root / WORKFLOWS / 'backend-tests.yml').read_text()
    block = re.search(r'POSTGRES_PACKAGES=\(\n(.*?)\n +\)\n', text, re.S)
    if not block:
        raise ValueError('cannot find POSTGRES_PACKAGES in backend-tests.yml')
    return set(block[1].split())


def check(root=ROOT, named=NAMED_PROJECTS, excluded_projects=EXCLUDED_PROJECTS,
          excluded_packages=EXCLUDED_PACKAGES):
    errors = []
    projects = config_projects(root)
    if not projects:
        raise ValueError(f'cannot find any project in {CONFIG}')
    # The planner only schedules cases that discovery collects.
    planned = planned_projects(root) & discovered_projects(root)
    for project, (workflow, marker) in sorted(named.items()):
        if marker not in (root / WORKFLOWS / workflow).read_text():
            errors.append(f'{workflow} no longer contains "{marker}" for project {project}')
    for project in sorted(projects - planned - set(named) - set(excluded_projects)):
        errors.append(f'Playwright project {project} is not run in CI and not excluded')
    for project in sorted(set(excluded_projects) - (projects - planned - set(named))):
        errors.append(f'Remove the stale Playwright exclusion for {project}')

    for name, reason in sorted({**excluded_projects, **excluded_packages}.items()):
        if not reason.strip():
            errors.append(f'Give a reason for excluding {name}')

    used, listed = postgres_packages(root), listed_packages(root)
    for package in sorted(used - listed - set(excluded_packages)):
        errors.append(f'{package} has Postgres tests but is not in POSTGRES_PACKAGES or excluded')
    for package in sorted(set(excluded_packages) - (used - listed)):
        errors.append(f'Remove the stale Postgres exclusion for {package}')
    return errors


if __name__ == '__main__':
    problems = check()
    for problem in problems:
        print(f'::error::{problem}')
    if problems:
        print('Run the code in CI, or record why not in .github/scripts/ci-coverage-check.py.')
    raise SystemExit(1 if problems else 0)
