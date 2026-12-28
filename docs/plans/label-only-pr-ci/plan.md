---
created: 2026-12-27
status: implemented
requirements:
  - REQ-CI-VERIFY-001
  - REQ-CI-VERIFY-002
  - REQ-CI-VERIFY-005
  - REQ-CI-VERIFY-006
  - REQ-CI-SSO-001
system_design:
  - ../../specs/ci/system-design/label-only-pr-ci.md
  - ../../specs/ci/system-design/obsolete-pr-cleanup.md
  - ../../specs/ci/system-design/sso-integration-verification.md
legacy_specs: []
---

# Implementation plan: Label-only PR verification

## Overview

Route every direct PR to applicable quick checks only. The persistent
`run-full-ci` label admits exactly one full set for a current candidate after
all six exact quick checks succeed. This restores the package omitted from
#6310 without a rollout flag or observer. The route and trusted starter come
first; the combined integration check verifies the merged #6313 quick-evidence
contracts and #6310 cleanup controls against current `main`.

## Scope

### In scope

- Normalize Backend, Frontend, E2E and SSO direct PR runs to quick-only for
  drafts, ready PRs, same-repository branches and forks, regardless of
  `KANDEV_REVIEW_FIRST_CI`.
- Preserve the six direct admission contexts: `Backend quick checks`,
  `Frontend quick checks`, `E2E quick checks` and the three common checks.
  Keep the existing required full-wrapper contexts and `Full CI Gate`; quick
  success cannot satisfy a full verdict.
- Keep `run-full-ci` persistent across pushes; start an admitted full set
  event-driven after six exact successes, with ordinary fork approval and
  current token scopes.
- Keep `safe-to-review` and unrelated labels out of Full CI admission.
- Preserve main push, merge-group and manual full suites; reconcile SSO
  direct skips and full-call verdicts.
- Integrate routing with #6313 reuse internals without changing the sibling's
  evidence production, matching or readback implementation.
- Recheck changed workflow definitions against #6310 exact cancellation
  selection and pinned cleanup scope, and rerun combined local controls.
- Update contributor and operator instructions to remove the flag-based
  rollout model.

### Out of scope

- Observer or staged rollout, repository-variable changes, new branch rules,
  permission changes, live cancellations or hosted re-runs.
- Quick-check evidence producer and reuse internals owned by #6313.
- Blanket approval for forks, automatic retry, auto-merge or any weakening of
  mandatory checks and tested-merge proof.

## Technical approach

Change job conditions in `.github/workflows/backend-tests.yml`,
`frontend-tests.yml`, `e2e-tests.yml` and
`sso-account-lifecycle-validation.yml` so direct `pull_request` events never
schedule expensive PR jobs. Keep expensive calls behind the reusable
`full_suite` input and preserve non-PR/manual paths. Use
`DIRECT_QUICK_CHECKS` plus `COMMON_QUICK_CHECKS` as the stable six-check
PR admission contract; keep `FULL_SUITE_JOBS` distinct for admitted wrappers.
Reconcile admission and waiter behavior with #6313 reuse contracts now merged to current `main`.
Keep `full-ci-gate.yml` metadata-only and its `actions: write` starter
separate; preserve the #6310 cleanup allowlist and action pins.

Update `GITHUB-OPERATIONS.md`,
`.agents/skills/feature-workflow/references/ci.md`,
`.agents/skills/pr-fixup/references/waiting.md` and
`docs/public/contributing.md` to describe the persistent label and six-check
wait. Remove rollout steps that depend on setting
`KANDEV_REVIEW_FIRST_CI`.

The route owns new direct-event and admission contract assertions. #6313
currently overlaps `full-ci-gate.py`, `full-ci.yml`, Backend/Frontend
workflow conditions and their contract tests. It continues to own exact
quick-evidence production, producer/input matching, reuse eligibility and
result readback. Preserve its admission outputs `reuse_backend` and
`reuse_frontend` through each suite `reuse_locator`; missing or empty locator
proof remains a fresh-execution fallback. This route owns direct event
conditions, admission and waiter consumers. It starts from current fresh
`main`, reconciles with the actual open #6313 candidate before integration,
and refreshes the comparison to `main` if #6313 lands.

## Tests

| Acceptance criteria | Evidence |
| --- | --- |
| AC-CI-VERIFY-001.7 | `GateTests.test_direct_pr_always_skips_expensive_jobs` evaluates Backend, Frontend, E2E and SSO direct job conditions for unset/false/true variable values, draft and ready PRs, same-repository and fork heads, with no label or `safe-to-review` alone. `FullCiGateTests.test_label_only_gate_requires_all_six_direct_quick_checks_and_full_suite` keeps quick contexts separate from full wrappers. |
| AC-CI-VERIFY-001.6 | `full-ci-admission.test.cjs` covers exact label-only requests, label persistence on pushes and reopen, non-request actions, current open main PR, duplicates and stale candidates. `FullCiGateTests.test_quick_admission_identity` and `test_admission_mode_accepts_requests_and_pushes` cover exact admission identity and events. |
| AC-CI-VERIFY-002.1, AC-CI-VERIFY-002.4 | `FullCiGateTests.test_direct_quick_success_cannot_satisfy_full_suite_verdict`, `test_label_only_gate_requires_all_six_direct_quick_checks_and_full_suite` and `test_missing_full_set_does_not_ask_to_relabel_a_new_commit` keep quick proof, admitted wrapper proof, exact merge evidence and current-head recovery distinct. |
| AC-CI-VERIFY-005.1, AC-CI-VERIFY-005.4 | `GateTests.test_label_requests_and_pushes_to_labeled_pull_requests_run_admission`, `test_cross_repository_fork_label_admission_ignores_review_first_mode` and `test_starter_reruns_only_the_selected_attempt` verify the persistent label, fork contexts and event-driven starter. The merged #6313 integration verifies reuse output names, consumer locator inputs and empty-proof fresh fallback. `QuickReuseEvidenceTests.test_consumer_cli_accepts_direct_and_full_workflow_context_for_each_leaf` models direct Backend/Frontend workflow refs for quick mode and `full-ci.yml` for full-suite mode, with always-run token bindings present. |
| AC-CI-VERIFY-006.1, AC-CI-VERIFY-006.2 | `GateTests.test_direct_pr_always_skips_expensive_jobs`, `test_sso_verdict_allocation`, `CleanupTests.test_cleanup_6245_selection`, `test_cleanup_updated_workflow_blob_selects_positive_candidate` proves the landed #6313 Backend blob and integrated Backend blob as offline positives; `test_cleanup_rejects_stale_workflow_blob_pin` rejects the unlanded 56fd candidate and stale E2E definition before writes. These join the direct SSO no-op allocation controls. |
| AC-CI-SSO-001.1 | `GateTests.test_direct_pr_always_skips_expensive_jobs` and `test_sso_verdict_allocation` cover the direct all-skipped no-op plus manual and admitted reusable full paths. |

## Work orders

- [x] [Task 01: Route and admit label-only PR verification](task-01-route-and-admit.md)

## Verification results

- Current implementation candidate is based on `origin/main`
  `783459cd4b526f365343ab0788e9a5434c1b4da6`, which includes merged #6313
  (`6a1139e834cfdbdf931b07f5a2359ddb7e4f4534`). Route-integrated Backend,
  Frontend and E2E workflow blobs are `6f8042bca4e85b2eb188123eb2e91fe63e0c2e50`,
  `3ed7561e5abaa3f7cbe6216c40abffb1e1c0bb64` and
  `19e1d345d2fac69c1235c97f1c5f261140334de4`.
- Local regressions pass: Full CI Gate 175, CI gates 26, Full CI admission 43,
  Backend workflow contracts 35, Frontend contracts 17, E2E contracts 30, SSO
  result tests 41, action pins 11, PR-docs workflow contract 8, and PR-docs
  tests 120. Direct quick routing stays separate from wrapper verdicts; reuse
  output-to-locator wiring and empty-proof fresh fallback pass.
- Workflow YAML and supported embedded-script checks pass. `actionlint` is
  unavailable. Docs catalog validation passes with 528 decisions and 2,501
  specifications; specification lint passes. Public-doc validation passes for
  62 pages and the public-doc test suite passes 63 tests.
- Read-only controls show corrected #6313 merged at head
  `56fb73be177e048b7e1798fbc201b0f493e2b029` via merge
  `6a1139e834cfdbdf931b07f5a2359ddb7e4f4534`; #6245 remains the offline
  cleanup positive fixture; and #6315 is open at
  `762fd73f2136289fae21ea0f9b7c6f968c71575d`. Backend run `52177883232`,
  Frontend `52177883246`, and E2E `52177883321` passed. Full CI Request
  `52177883417` was skipped. The main ruleset still requires the six existing
  direct contexts and `Full CI Gate` from integration 15368.
- The required full `zizmor .github/workflows` scan exits 14 on existing
  repository findings. The targeted scan of all six changed workflows compared
  with exact `origin/main` files reports the same two findings (Backend Windows
  `shell: cmd` and the existing E2E source-map interpolation) and no new
  findings.
- The workflow-shaped reuse consumer regression passes for direct Backend/
  Frontend quick calls and admitted Full CI calls; both always-run consumer
  steps retain `GITHUB_TOKEN` and `GITHUB_API_URL`. Cleanup positive controls
  cover landed Backend `e2b4fadfc067313b72e7800baa37b03d5d0ea3ee` and the
  integrated Backend/E2E definitions. Stale Backend `bc24bac431cda827ab5b218ae103c27e1f8adbc7`, superseded
  candidate `56fd41b2120893e9fcc5ab06bcd5abf2032bf4fd` and old E2E
  `ca7866a9afe60dfe7fe8ea83b83959f3e99601fc` reject before writes. The
  cancellation diff audit confirms the route did not weaken cancellation,
  permission, checkout or PR-code execution boundaries.
- The first current-base CI-gates run surfaced six stale fork-fixture
  expectations for the removed rollout-variable gate. The fixture was corrected
  to match exact-label admission and the full suite passed. No hosted workflow
  was dispatched or rerun, no live run was cancelled, no setting changed, and
  no merge or push was performed.

## Risks

- #6313 merged as `6a1139e834cfdbdf931b07f5a2359ddb7e4f4534`; current main
  `783459cd4b526f365343ab0788e9a5434c1b4da6` contains its reuse producer and
  consumer contracts. The route-integrated Backend/Frontend/E2E workflow blobs
  are `6f8042bca4e85b2eb188123eb2e91fe63e0c2e50`,
  `3ed7561e5abaa3f7cbe6216c40abffb1e1c0bb64` and
  `19e1d345d2fac69c1235c97f1c5f261140334de4`; rerun combined controls after
  any later base change.
- An incorrect reusable-call or waiter condition can either allocate broad
  work too early or leave a labeled PR without a recovery path. The early
  negative scenario and exact-success admission tests are blocking.
- A changed workflow can accidentally widen the #6310 cleanup selector or
  conflict with its SHA-pinned scope. Preserve the selector and prove the
  combined suite before handoff.
- No post-change hosted experiment is authorized. Implementation evidence
  must use local contract tests and ordinary CI only.
