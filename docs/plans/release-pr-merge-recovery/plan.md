---
created: 2026-11-29
status: complete
requirements:
  - REQ-RELEASE-RELEASE-PR-QUEUE-BYPASS-001
  - REQ-RELEASE-RELEASE-PR-QUEUE-BYPASS-002
system_design:
  - ../../specs/release/system-design/release-pr-queue-bypass.md
legacy_specs: []
---

# Implementation plan for release PR merge recovery

## Overview

Release run 46266123597 created PR #5578. GitHub returned `504 Gateway Timeout`
during the workflow's only merge attempt. The `prepare` job failed before it
could verify the merge or sign a tag. [Failed merge job](https://github.com/kdlbs/kandev/actions/runs/46266123597/job/141356642097#step:14:1)

The release system owns this recovery because the result determines whether the
current Stable run can proceed to tag signing. The work starts with a failing
test that replays the 504 against the shell used by the workflow. The same work
order implements the fix and updates the release runbook.
[Requirements](../../specs/release/requirements/release-pr-queue-bypass.md)

## Scope

The work covers transient GitHub errors in `Merge release PR with administrator
token` and the workflow's decision to continue or stop before signing.

## Technical approach

Keep the retry in the existing workflow step so it can reuse the generated PR
URL and head. Use the regular token to read the PR after each transient error.
Retain the `Select merged release commit` verification before signing.
[System design](../../specs/release/system-design/release-pr-queue-bypass.md)

## Tests

Use `step_run_script` in `.github/scripts/release-workflow-contract_test.py` to
run the actual merge step with stubbed `gh` and `sleep` commands. Record
attempts, arguments, token selection, and delays. Assert that the existing
selection step still gates tag signing.

| Acceptance criteria | Cases |
| --- | --- |
| `AC-RELEASE-RELEASE-PR-QUEUE-BYPASS-002.1` | 504 followed by the expected open PR and a successful retry. |
| `AC-RELEASE-RELEASE-PR-QUEUE-BYPASS-002.2` | 504 followed by the expected merged PR. The step makes one merge call. |
| `AC-RELEASE-RELEASE-PR-QUEUE-BYPASS-002.3` | Permanent error, changed head or target, closed PR, unreadable state, and retry exhaustion. |
| `AC-RELEASE-RELEASE-PR-QUEUE-BYPASS-001.3`, `.5`, `.7`, `.8` | The existing contract tests cover token use, merge arguments, and tag source selection. |

## Work orders

- [x] [Task 01. Recover the release PR merge](task-01-retry-merge.md)

## Verification results

- Red: `ReleaseWorkflowContractTest.test_normal_release_retries_after_transient_merge_error` failed before the workflow change because the merge step had no retry behavior.
- Green: the focused merge tests passed after the workflow change.
- The merge classifier accepts both `HTTP 5xx:` and `non-200 OK status code: 5xx` diagnostics only at a line start after the optional `failed to merge pull request:` prefix, so gateway text in a response body cannot trigger a retry.
- The administrator token is unexported from the script environment and passed as `GH_TOKEN` only to the merge subprocess. PR reads receive the ordinary token and no administrator token.
- `python3 .github/scripts/release-workflow-contract_test.py` passed 86 tests.
- `python3 .github/scripts/lint-action-pinning_test.py` passed 9 tests.
- `node scripts/validate-public-docs.mjs` validated 56 published docs pages.
- `python3 scripts/list-docs.py validate` validated 470 decisions and 2146 specifications.
- `python3 scripts/lint-spec-files.py --all` passed.
- `zizmor .github/workflows` reported 241 findings on both the base revision and the change: 1 informational, 3 low, 0 medium, 6 high; 3 ignored and 228 suppressed. Per-rule and per-file counts are identical, so the change adds no workflow finding.
- `git diff --check` passed.

## Risks

GitHub can return an error after it applies a merge. A retry that does not
read the same PR can report a failure for a merge that already succeeded. A
longer outage can exhaust all three attempts. The runbook covers the operator's
decision after a failed run.
