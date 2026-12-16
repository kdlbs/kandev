---
created: 2026-12-15
status: implemented
requirements:
  - REQ-CI-WALKTHROUGH-RECOVERY-001
  - REQ-UI-PR-WALKTHROUGH-001
system_design:
  - ../../specs/ci/system-design/walkthrough-recovery.md
  - ../../specs/ui/system-design/pr-walkthrough.md
legacy_specs: []
---

# Implementation Plan: Walkthrough generation recovery

## Overview

Address the runner interruption first, then reduce wasted free attempts.
The orders are independently testable and share workflow contract tests.
See the recovery [requirements](../../specs/ci/requirements/walkthrough-recovery.md)
and [design](../../specs/ci/system-design/walkthrough-recovery.md), plus the
walkthrough [requirements](../../specs/ui/requirements/pr-walkthrough.md) and
[model fallback design](../../specs/ui/system-design/pr-walkthrough.md#model-discovery-and-fallback).

## Scope

Cover one guarded generation rerun and free-tier eligibility. Exclude general
backoff, artifact caching, provider changes and rendered UI. No viewports apply.

## Technical approach

Replay the failed run through a trusted recovery helper and exercise quota
classification inside the current supervisor. Preserve publication gates.

## Provider compatibility

| Path | Supported transport and identity | Accepted tier signal | Verification | Unsupported shape |
| --- | --- | --- | --- | --- |
| `opencode` free candidates | Structured CLI log with `level=ERROR`, `message` `stream error` or `failed`, explicit matching `providerID=opencode` and selected `modelID`; catalog discovery requires explicit free pricing and text/tool capabilities | `AI_APICallError: FreeUsageLimitError` or exact `FreeUsageLimitError` detail from the selected free model | `test_provider_error_classification_matches_cli_signatures`, `test_free_tier_scope_requires_explicit_matching_provider_and_model`, `test_sanitized_free_tier_fixture_skips_remaining_free_models_and_uses_go` | Generic or model quota, rate limits, unavailable models, repeated `AI_RetryError` failures, title errors, mismatched identities, and injected text keep ordinary rotation or are ignored; no paid shortcut |
| `opencode-go` fallback | Structured CLI log with explicit matching `providerID=opencode-go` and requested `modelID` | None; Go quota and usage failures stay `model_quota` | `test_go_fallback_follows_exhausted_free_models`, `test_go_fallback_model_timeout_is_terminal`, `test_provider_error_classification_matches_cli_signatures` | Requires existing key and remaining shared deadline; cancellation, cleanup failure, or expiration prevents invocation |

## Tests

Run both orders' Python commands and retain sanitized request and attempt
traces. Include negative controls for revocation and misleading quota text.

## Test mapping

- AC-CI-WALKTHROUGH-RECOVERY-001.1: `.github/scripts/pr-walkthrough-recovery_test.py`
  `test_recovers_incident_interruption_with_one_job_rerun`,
  `test_resolves_missing_run_association_from_exact_head_commit`,
  `test_bounds_large_run_history_after_reaching_source_run`,
  `test_large_run_history_reaches_source_on_later_page`,
  `test_large_run_history_detects_newer_eligible_run`,
  `test_cli_reads_trusted_environment_and_writes_step_summary`; workflow
  contract tests `test_recovery_workflow_recovers_only_completed_failed_first_attempts`,
  `test_recovery_job_uses_pinned_trusted_checkout_and_hardened_helper`,
  `test_retried_generation_rechecks_live_eligibility_before_context`,
  `test_recovery_preserves_publication_and_link_gates`.
- AC-CI-WALKTHROUGH-RECOVERY-001.2: `.github/scripts/pr-walkthrough-recovery_test.py`
  `test_skips_disabled_automation_without_api_requests`,
  `test_skips_denied_source_states_and_signatures`,
  `test_rejects_old_generation_signature_without_live_eligibility_step`,
  `test_rejects_live_eligibility_step_that_ran_on_first_attempt`,
  `test_skips_ambiguous_or_mismatched_commit_associations`,
  `test_skips_unauthorized_fork_and_accepts_label_or_allowlist`,
  `test_live_approval_matches_labels_and_allowlist_case_insensitively`,
  `test_refreshes_authorization_immediately_before_dispatch`,
  `test_refreshes_attempt_state_immediately_before_dispatch`,
  `test_refreshed_ambiguous_source_association_skips_dispatch`,
  `test_refreshed_changed_source_association_skips_dispatch`,
  `test_refreshed_changed_source_head_skips_dispatch`,
  `test_skips_superseded_work_for_a_newer_eligible_run`,
  `test_resolves_empty_newer_association_and_checks_generation_job`,
  `test_empty_newer_association_with_skipped_job_still_dispatches`,
  `test_ignores_newer_in_progress_run_with_skipped_generation_job`,
  `test_ignores_newer_ineligible_or_unrelated_runs`,
  `test_duplicate_delivery_after_successful_rerun_does_not_post_again`,
  `test_manual_rerun_second_attempt_is_not_dispatched_again`,
  `test_lost_rerun_response_fails_visibly_without_a_second_post`,
  `test_api_failure_is_summarized_without_payload_or_token`,
  `test_verify_live_accepts_eligible_pr_and_denies_revoked_access`,
  `test_verify_live_denies_stale_head_draft_closed_and_bad_allowlist`.
- AC-UI-PR-WALKTHROUGH-001.16: `.github/scripts/pr-walkthrough-runner_test.py`
  `test_provider_error_classification_matches_cli_signatures`,
  `test_free_tier_scope_requires_explicit_matching_provider_and_model`,
  `test_contradictory_provider_free_tier_signal_does_not_rotate_or_escalate`,
  `test_sanitized_free_tier_fixture_skips_remaining_free_models_and_uses_go`,
  `test_generic_quota_keeps_free_rotation_even_with_go_available`,
  `test_injected_free_tier_text_does_not_authorize_paid_fallback`,
  `test_quota_error_rotates_models_while_the_process_stays_live`,
  `test_rate_limit_error_rotates_models_while_the_process_stays_live`,
  `test_model_not_found_rotates_to_the_next_candidate`.
- AC-UI-PR-WALKTHROUGH-001.17: `.github/scripts/pr-walkthrough-runner_test.py`
  `test_sanitized_free_tier_fixture_skips_remaining_free_models_and_uses_go`,
  `test_go_fallback_follows_exhausted_free_models`,
  `test_go_fallback_is_skipped_without_credentials`,
  `test_go_fallback_model_timeout_is_terminal`,
  `test_free_tier_exhaustion_without_credentials_skips_paid_fallback`,
  `test_free_tier_exhaustion_cleanup_failure_prevents_paid_fallback`,
  `test_free_tier_exhaustion_after_deadline_prevents_paid_fallback`,
  `test_free_tier_exhaustion_cancellation_prevents_paid_fallback`.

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

- `python3 .github/scripts/pr-walkthrough-recovery_test.py`: 29 tests pass.
  Fake GitHub API traces cover one dispatched job rerun, zero dispatch skip
  cases, live authorization refresh and revocation, duplicate delivery,
  attempt bounds, lost responses, API failures, live eligibility, exact-commit
  PR association fallback, empty newer-run association resolution, skipped
  newer label runs, refreshed ambiguous or changed source identity, refreshed
  head and repository checks, case-insensitive approval, required skipped live
  step signature, and bounded superseded-run checks across large histories
  including newer eligible runs.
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
- Automated review follow-up moved free-model eligibility ownership to the
  canonical UI walkthrough requirement, mapped acceptance criteria to exact
  test methods, documented the provider compatibility matrix, and required the
  skipped live eligibility step in the generation signature so pre-deployment
  workflows cannot be rerun without the live gate.
- Live deployment verification remains after merge: observe the next qualifying
  interrupted run for one second generation attempt and a current-head link.
  Local fake processes cannot prove GitHub's live rerun behavior.

## Risks

Run metadata may omit PR associations. Resolve the exact head commit's pull
request association once and skip missing, ambiguous, or mismatched results.
A free-tier signal must establish scope or ordinary rotation remains in effect.

## Open questions

None blocking.
