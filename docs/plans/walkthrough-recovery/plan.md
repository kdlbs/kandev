---
created: 2026-12-15
status: implemented
requirements:
  - REQ-CI-WALKTHROUGH-RECOVERY-001
  - REQ-CI-WALKTHROUGH-RECOVERY-002
system_design:
  - ../../specs/ci/system-design/walkthrough-recovery.md
legacy_specs: []
---

# Implementation Plan: Walkthrough generation recovery

## Overview

Address the runner interruption first, then reduce wasted free attempts.
The orders are independently testable and share workflow contract tests.
See the [requirements](../../specs/ci/requirements/walkthrough-recovery.md)
and [design](../../specs/ci/system-design/walkthrough-recovery.md).

## Scope

Cover one guarded generation rerun and free-tier eligibility. Exclude general
backoff, artifact caching, provider changes and rendered UI. No viewports apply.

## Technical approach

Replay the failed run through a trusted recovery helper and exercise quota
classification inside the current supervisor. Preserve publication gates.

## Tests

Run both orders' Python commands and retain sanitized request and attempt
traces. Include negative controls for revocation and misleading quota text.

## E2E tests

Use offline workflow contracts and subprocess fixtures. After deployment,
check the next qualifying interruption for a single second attempt and a
verified current-head link on success. Never force a production outage.

## Work orders

- [x] [Task 01: Recover interrupted generation once](task-01-runner-recovery.md)
- [x] [Task 02: Skip exhausted free models](task-02-free-quota.md)

## Verification results

Implemented both work orders against `ae3dde58af96` with uncommitted
working-tree changes. Sanitized request and attempt traces are retained under
`docs/plans/walkthrough-recovery/evidence/`.

- `python3 .github/scripts/pr-walkthrough-recovery_test.py`: 27 tests pass.
  Fake GitHub API traces cover one dispatched job rerun, zero dispatch skip
  cases, live authorization refresh and revocation, duplicate delivery,
  attempt bounds, lost responses, API failures, live eligibility, exact-commit
  PR association fallback, empty newer-run association resolution, skipped
  newer label runs, refreshed ambiguous or changed source identity, refreshed
  head and repository checks, case-insensitive approval, and bounded
  superseded-run checks across large histories including newer eligible runs.
- `python3 .github/scripts/pr-walkthrough-runner_test.py`: 61 tests pass.
  Cases cover explicit free-tier scope requiring matching provider and model
  identities, shared Go fallback without remaining free attempts, generic quota
  rotation, contradictory-provider and injected patch-text negative controls,
  and cancellation, cleanup, credential, and deadline guards.
- `python3 .github/scripts/pr-walkthrough-workflow-contract_test.py`: 35 tests
  pass, including recovery permissions, trusted checkout, live rerun checks,
  publication and link gates, and CI registration.
- `python3 .github/scripts/lint-action-pinning_test.py` (9 tests) and
  `python3 .github/scripts/lint-action-pinning.py` pass; all workflow action
  refs are SHA-pinned.
- Walkthrough history, body helper, context, renderer, and verifier suites pass.
- `python3 scripts/list-docs.py validate`, `python3 scripts/lint-spec-files.py
  --all`, and `git diff --check` pass. `zizmor` reports only the expected
  dangerous-trigger warning for the new `workflow_run` and existing triggers.
- Review follow-up bounded the superseded-run query with `created>=` and
  stopped pagination at the source run or older IDs, and fixed provider/model
  attribution so the tier shortcut requires explicit matching identities while
  contradictory providers are ignored. The probe output is retained as
  `review-probe-attempt2.txt`: large history dispatches once, contradictory
  attribution returns `None`, and absent-provider identity keeps ordinary
  model quota rotation.
- Automated PR review follow-up resolved missing run PR associations via the
  exact-head commit pull-request endpoint, required newer runs to have an
  eligible non-skipped generation job, and matched labels and allowlist logins
  case-insensitively. The real incident run API response exposed the empty
  `pull_requests` association shape; fallback resolution requires one matching
  PR and rejects missing, ambiguous, malformed, or mismatched results.
- Renewed review follow-up resolved omitted newer-run associations with the
  same exact-head commit lookup before inspecting generation jobs, and refreshed
  source identity re-resolution now rejects ambiguous, changed, or mismatched
  PR/head/repository state before dispatch. The renewed reviewer cross-check
  retained under evidence confirms active newer generation suppresses recovery,
  skipped newer jobs still dispatch, and refreshed ambiguity makes zero POSTs.
- Live deployment verification remains after merge: observe the next qualifying
  interrupted run for one second generation attempt and a current-head link.
  Local fake processes cannot prove GitHub's live rerun behavior.

## Risks

Run metadata may omit PR associations. Resolve the exact head commit's pull
request association once and skip missing, ambiguous, or mismatched results.
A free-tier signal must establish scope or ordinary rotation remains in effect.

## Open questions

None blocking.
