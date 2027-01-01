"""Keep one open issue while the nightly run on main is failing."""
import json
import os
import subprocess

LABEL = 'nightly-ci'
TITLE = 'Nightly CI is failing on main'
MAX_JOBS = 30


def gh(*args):
    return subprocess.run(['gh', *args], check=True, capture_output=True, timeout=60,
                          text=True).stdout


def failed_jobs(repo, run_id, attempt):
    """Return Markdown links to failed jobs, or nothing if GitHub cannot list them."""
    try:
        out = gh('api', '--paginate',
                 f'repos/{repo}/actions/runs/{run_id}/attempts/{attempt}/jobs?per_page=50',
                 '--jq', '.jobs[] | select(.conclusion == "failure" or .conclusion == "timed_out")'
                         ' | "- [\\(.name)](\\(.html_url))"')
    except (OSError, subprocess.SubprocessError):
        return []
    return out.splitlines()


def open_issue(repo):
    found = json.loads(gh('issue', 'list', '--repo', repo, '--label', LABEL, '--state', 'open',
                          '--limit', '1', '--json', 'number'))
    return str(found[0]['number']) if found else None


def report(env):
    repo, run_id, attempt = env['GITHUB_REPOSITORY'], env['GITHUB_RUN_ID'], env['GITHUB_RUN_ATTEMPT']
    run = f"[run]({env['GITHUB_SERVER_URL']}/{repo}/actions/runs/{run_id}/attempts/{attempt})"
    commit = env['GITHUB_SHA']
    failed = sorted(name for name, job in json.loads(env['NEEDS']).items()
                    if job['result'] != 'success')
    issue = open_issue(repo)
    if not failed:
        if issue:
            gh('issue', 'comment', issue, '--repo', repo, '--body',
               f'The nightly {run} passed on {commit}. Close this issue once the earlier'
               ' failures are fixed or confirmed as flaky.')
        return
    jobs = failed_jobs(repo, run_id, attempt)
    lines = [f'The nightly {run} failed on {commit}.', '',
             f"Failed suites: {', '.join(failed)}."]
    if jobs:
        lines += ['', *jobs[:MAX_JOBS]]
        if len(jobs) > MAX_JOBS:
            lines.append(f'- and {len(jobs) - MAX_JOBS} more')
    if mention := env.get('NIGHTLY_MENTION'):
        lines += ['', f'cc @{mention}']
    body = '\n'.join(lines)
    if issue:
        gh('issue', 'comment', issue, '--repo', repo, '--body', body)
        return
    gh('label', 'create', LABEL, '--repo', repo, '--force', '--color', 'B60205',
       '--description', 'Nightly full run of main')
    gh('issue', 'create', '--repo', repo, '--title', TITLE, '--label', LABEL, '--body', body)


if __name__ == '__main__':
    report(os.environ)
