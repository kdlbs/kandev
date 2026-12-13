---
id: "01-retry-merge"
title: "Recover the release PR merge"
status: done
wave: 1
depends_on: []
plan: "plan.md"
requirements:
  - REQ-RELEASE-RELEASE-PR-QUEUE-BYPASS-001
  - REQ-RELEASE-RELEASE-PR-QUEUE-BYPASS-002
acceptance_criteria:
  - AC-RELEASE-RELEASE-PR-QUEUE-BYPASS-001.3
  - AC-RELEASE-RELEASE-PR-QUEUE-BYPASS-001.5
  - AC-RELEASE-RELEASE-PR-QUEUE-BYPASS-001.7
  - AC-RELEASE-RELEASE-PR-QUEUE-BYPASS-001.8
  - AC-RELEASE-RELEASE-PR-QUEUE-BYPASS-002.1
  - AC-RELEASE-RELEASE-PR-QUEUE-BYPASS-002.2
  - AC-RELEASE-RELEASE-PR-QUEUE-BYPASS-002.3
system_design:
  - ../../specs/release/system-design/release-pr-queue-bypass.md
---

# Task 01. Recover the release PR merge

## Summary

Give the normal Stable release a bounded retry after a GitHub gateway error.
Read the PR before a second merge attempt so the job can recognize an attempt
that already succeeded.

## Scope

- Add `test_normal_release_retries_after_transient_merge_error` to the existing
  contract suite. Execute the actual merge step with a stub that returns 504
  then succeeds. Verify that this test fails before editing the workflow.
- Add the retry and state validation to `Merge release PR with administrator
  token`. Keep the existing source verification in `Select merged release commit`.
- Cover the other cases from the plan. Document the checks an operator uses
  before starting a new run after the retry budget expires.

## Acceptance

- The workflow retries an eligible open PR at the expected head and accepts a
  verified merge of that head after an ambiguous error.
- Permanent errors and invalid PR states stop the workflow before signing. The
  workflow logs the PR and reason after a failed or exhausted attempt.
- Tests verify the retry count, delays, token use, and guard arguments. The
  release runbook describes the retry and recovery behavior.

## Verification

Run these commands from the repository root.

```bash
python3 .github/scripts/release-workflow-contract_test.py
python3 .github/scripts/lint-action-pinning_test.py
node scripts/validate-public-docs.mjs
python3 scripts/list-docs.py validate
python3 scripts/lint-spec-files.py --all
zizmor .github/workflows
git diff --check
```

Record which workflow findings from `zizmor` are present on the base revision.

## Files likely touched

- `.github/workflows/release.yml`
- `.github/scripts/release-workflow-contract_test.py`
- `docs/public/release-process.md`

## Dependencies

None.

## Risks

- The GitHub CLI can change the format of its errors. Match the HTTP status
  diagnostic and make other merge errors terminal.
- A successful merge can take time to appear in the PR API. The same PR URL
  and `--match-head-commit` protect attempts that follow an open response.

## Parallelism

`sequential`

## Inputs

- [Stable release PR requirements](../../specs/release/requirements/release-pr-queue-bypass.md)
- [Stable release PR design](../../specs/release/system-design/release-pr-queue-bypass.md)
- [Release runbook](../../public/release-process.md#normal-release-flow)

## Results

- Red: `ReleaseWorkflowContractTest.test_normal_release_retries_after_transient_merge_error` failed before the workflow change because the merge step had no retry behavior.
- Green: `test_normal_release_retries_after_transient_merge_error`, `test_normal_release_accepts_merge_after_transient_error`, and `test_normal_release_stops_before_tag_on_unrecoverable_merge_state` passed.
- The merge step uses `RELEASE_PR_BYPASS_TOKEN` only for `gh pr merge --admin --squash --match-head-commit`. It reads the PR with `GITHUB_TOKEN`.
- The administrator token is removed from the environment inherited by helpers and is passed as `GH_TOKEN` only to the merge subprocess.
- Transient diagnostics are recognized in both `HTTP 504:` and `non-200 OK status code: 504` formats. Only a leading diagnostic after the optional `failed to merge pull request:` prefix counts; gateway text in a response body is ignored.
- After HTTP 502, 503, or 504 the step waits 15 seconds, then 30 seconds, reads `state`, `headRefOid`, and `baseRefName`, and makes at most three merge attempts. A merge of the expected head into `main` proceeds to `Select merged release commit`; every other state stops the run and names the PR and reason.
- `docs/public/release-process.md` describes the retry and limits same-run reruns to an unchanged `main` SHA and release baseline.
- `python3 .github/scripts/release-workflow-contract_test.py` passed 86 tests.
- `python3 .github/scripts/lint-action-pinning_test.py` passed 9 tests.
- `node scripts/validate-public-docs.mjs` validated 56 pages.
- `python3 scripts/list-docs.py validate` and `python3 scripts/lint-spec-files.py --all` passed.
- `zizmor .github/workflows` reported the same 241 findings as the base revision, with identical per-rule counts.
- `git diff --check` passed.
