---
id: "02-one-repository-double"
specification_version: 1
title: "One repository double"
status: done
wave: 2
depends_on: []
finishes_after:
  - "01-complete-bounded-vet"
plan: "plan.md"
requirements:
  - REQ-PLATFORM-WINDOWS-VET-002
acceptance_criteria:
  - AC-PLATFORM-WINDOWS-VET-002.1
  - AC-PLATFORM-WINDOWS-VET-002.3
system_design:
  - ../../specs/platform/system-design/windows-static-verification.md
---

# Task 02: One repository double

## Summary

Make `repoDouble` the only orchestrator test type that embeds the task
repository, and convert the other doubles into override values.

## In scope

- `repoDouble`, its signature check, and the embedding guard.
- Converting the embedding declarations and their construction sites.
- One line in `apps/backend/AGENTS.md` about the rule.

## Out of scope

- Production code, interface doubles, and other packages.
- Changing what any test asserts.

## Acceptance

- Test names, outcomes, and skips in `internal/orchestrator` are unchanged,
  apart from the new guard tests.
- Statement coverage of production orchestrator code does not drop.
- The package test compile peaks below 8 GiB.

## Scenarios

```json
{"version":1,"inputs":["apps/backend/AGENTS.md","apps/backend/internal/orchestrator/agent_delivery_queue_settlement_test.go","apps/backend/internal/orchestrator/agent_delivery_step_completion_test.go","apps/backend/internal/orchestrator/antigravity_session_identity_test.go","apps/backend/internal/orchestrator/automation_start_ownership_test.go","apps/backend/internal/orchestrator/ceiling_dispatch_admission_test.go","apps/backend/internal/orchestrator/ceiling_entry_terminal_test.go","apps/backend/internal/orchestrator/ceiling_replay_progress_test.go","apps/backend/internal/orchestrator/ceiling_replay_required_state_test.go","apps/backend/internal/orchestrator/ceiling_summary_recovery_test.go","apps/backend/internal/orchestrator/context_continuation_route_test.go","apps/backend/internal/orchestrator/context_window_budget_test.go","apps/backend/internal/orchestrator/deferred_discard_test.go","apps/backend/internal/orchestrator/deferred_launch_consume_test.go","apps/backend/internal/orchestrator/deferred_launch_orchestrator_write_protection_test.go","apps/backend/internal/orchestrator/dependency_prepared_session_test.go","apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go","apps/backend/internal/orchestrator/dynamic_policy_recovery_flag_test.go","apps/backend/internal/orchestrator/dynamic_policy_recovery_race_test.go","apps/backend/internal/orchestrator/dynamic_restart_recovery_caller_test.go","apps/backend/internal/orchestrator/dynamic_restart_recovery_projection_test.go","apps/backend/internal/orchestrator/dynamic_restart_recovery_test.go","apps/backend/internal/orchestrator/dynamic_stranded_starting_route_test.go","apps/backend/internal/orchestrator/dynamic_unclassified_empty_turn_test.go","apps/backend/internal/orchestrator/dynamic_unclassified_workflow_fence_test.go","apps/backend/internal/orchestrator/event_handlers_agent_error_evaluate_only_test.go","apps/backend/internal/orchestrator/event_handlers_agent_recovery_workspace_test.go","apps/backend/internal/orchestrator/event_handlers_automation_round40_test.go","apps/backend/internal/orchestrator/event_handlers_children_completed_turn_test.go","apps/backend/internal/orchestrator/event_handlers_github_pr_workflow_retry_test.go","apps/backend/internal/orchestrator/event_handlers_model_options_test.go","apps/backend/internal/orchestrator/event_handlers_queue_lifecycle_test.go","apps/backend/internal/orchestrator/event_handlers_stale_created_autostart_test.go","apps/backend/internal/orchestrator/event_handlers_workflow_reset_rebind_test.go","apps/backend/internal/orchestrator/event_handlers_workflow_wip_deferral_test.go","apps/backend/internal/orchestrator/fresh_session_recovery_projection_test.go","apps/backend/internal/orchestrator/fresh_start_commit_schedule_test.go","apps/backend/internal/orchestrator/fresh_start_submission_review_test.go","apps/backend/internal/orchestrator/fresh_start_submission_test.go","apps/backend/internal/orchestrator/fresh_start_workflow_context_test.go","apps/backend/internal/orchestrator/fresh_start_workflow_fixture_test.go","apps/backend/internal/orchestrator/launch_retry_test.go","apps/backend/internal/orchestrator/materialized_route_profile_guard_race_test.go","apps/backend/internal/orchestrator/native_resume_readiness_test.go","apps/backend/internal/orchestrator/native_resume_refusal_log_test.go","apps/backend/internal/orchestrator/office_task_status_test.go","apps/backend/internal/orchestrator/passthrough_prompt_publication_test.go","apps/backend/internal/orchestrator/peer_message_initial_launch_test.go","apps/backend/internal/orchestrator/primary_promotion_regression_test.go","apps/backend/internal/orchestrator/primary_session_candidate_test.go","apps/backend/internal/orchestrator/queue_user_prompt_fastpath_test.go","apps/backend/internal/orchestrator/queue_user_prompt_runtime_unavailable_test.go","apps/backend/internal/orchestrator/recovery_preflight_release_test.go","apps/backend/internal/orchestrator/remote_continuity_preparation_test.go","apps/backend/internal/orchestrator/repo_double_guard_test.go","apps/backend/internal/orchestrator/repo_double_test.go","apps/backend/internal/orchestrator/scheduling_orphan_interruption_test.go","apps/backend/internal/orchestrator/scheduling_orphan_state_race_test.go","apps/backend/internal/orchestrator/session_delivery_settled_response_test.go","apps/backend/internal/orchestrator/session_history_continuation_test.go","apps/backend/internal/orchestrator/session_launch_prompt_integrity_test.go","apps/backend/internal/orchestrator/session_launch_test.go","apps/backend/internal/orchestrator/session_recovery_guidance_test.go","apps/backend/internal/orchestrator/session_sandbox_recovery_test.go","apps/backend/internal/orchestrator/session_shutdown_delete_test.go","apps/backend/internal/orchestrator/session_shutdown_recovery_test.go","apps/backend/internal/orchestrator/silent_restart_recovery_trigger_test.go","apps/backend/internal/orchestrator/step_completion_outcomes_test.go","apps/backend/internal/orchestrator/step_entry_number_prompt_test.go","apps/backend/internal/orchestrator/stuck_signal_projection_test.go","apps/backend/internal/orchestrator/stuck_signal_watchdog_test.go","apps/backend/internal/orchestrator/task_operations_test.go","apps/backend/internal/orchestrator/task_start_workflow_prompt_test.go","apps/backend/internal/orchestrator/task_title_branch_service_test.go","apps/backend/internal/orchestrator/task_title_prompt_paths_test.go","apps/backend/internal/orchestrator/task_title_prompt_test.go","apps/backend/internal/orchestrator/watcher_auto_start_defaults_test.go","apps/backend/internal/orchestrator/workflow_cross_step_promotion_identity_test.go","apps/backend/internal/orchestrator/workflow_session_target_test.go","apps/backend/internal/orchestrator/workflow_session_user_settings_restore_test.go","apps/backend/internal/orchestrator/workflow_session_user_settings_test.go","apps/backend/internal/orchestrator/workflow_start_prompt_admission_test.go","apps/backend/internal/orchestrator/workflow_switch_launch_race_test.go","apps/backend/internal/orchestrator/workflow_turn_start_profile_error_test.go","apps/backend/internal/orchestrator/workflow_turn_start_state_test.go",".github/workflows/backend-tests.yml",".github/scripts/backend-tests-workflow-contract_test.py",".github/scripts/ci-windows-vet-sample.ps1",".github/scripts/ci-go-action-timings.py",".github/scripts/ci-go-action-timings_test.py","docs/plans/windows-vet-runtime/evidence.md","docs/plans/windows-vet-runtime/proof/cached-findings.txt","docs/plans/windows-vet-runtime/proof/hosted-shards.txt","docs/plans/windows-vet-runtime/proof/hosted-vet.txt","docs/plans/windows-vet-runtime/proof/orchestrator-package.txt","docs/plans/windows-vet-runtime/proof/repo-double.txt","docs/plans/windows-vet-runtime/proof/timing-summary.txt","docs/plans/windows-vet-runtime/proof/vet-contract.txt"],"scenarios":[{"id":"double-signature","ac":["AC-PLATFORM-WINDOWS-VET-002.1"],"owner":"02-one-repository-double","setup":"override with a misspelled method and one with a wrong signature","action":"construct the double","expected":"construction fails and names the method","check":"go test -run TestRepoDouble","surfaces":[]},{"id":"embedding-guard","ac":["AC-PLATFORM-WINDOWS-VET-002.3"],"owner":"02-one-repository-double","setup":"source sample with a second embedding struct","action":"run the guard","expected":"failure names the type","check":"go test -run TestRepoDouble","surfaces":[]},{"id":"compile-memory","ac":["AC-PLATFORM-WINDOWS-VET-002.1"],"owner":"02-one-repository-double","risk":"high","cadence":"early","setup":"converted package and four processors","action":"compile the test package","expected":"peak compile memory below 8 GiB","check":"build lock log or sampler peak","surfaces":[]},{"id":"integrated-windows-vet","ac":["AC-PLATFORM-WINDOWS-VET-002.1","AC-PLATFORM-WINDOWS-VET-002.3"],"owner":"02-one-repository-double","verification_kind":"hosted","prerequisites":["open pull request with a Backend Tests run","test results and coverage artifacts from a main run at the base commit"],"setup":"both tasks on the PR head","action":"compare shard artifacts and inspect the compile job","expected":"same orchestrator test outcomes, no coverage drop, Vet within 30 minutes without memory pressure in the samples","check":"gh run download and gh run view","surfaces":[]}]}
```

The one-double design needs no double to add methods that the repository lacks,
and no double to embed another double. Both held at `9a08c8c6cb0`. Check them
again before editing.

## Verification

`compile-memory` is checked first: convert a few doubles, confirm that the cost
falls per converted type, then convert the rest. The likely failure is a double
that silently stops injecting. The signature check and the coverage comparison
expose it.

Run one full package test locally after conversion. Do not compile the
unconverted package again on the shared host. Take the baseline from CI
artifacts.

```bash
(cd apps/backend && go test -trimpath -count=1 -run 'TestRepoDouble' ./internal/orchestrator)
(cd apps/backend && go test -trimpath -count=1 ./internal/orchestrator)
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/repo_double_test.go`
- `apps/backend/internal/orchestrator/repo_double_guard_test.go`
- About 72 other `apps/backend/internal/orchestrator/*_test.go` files
- `apps/backend/AGENTS.md`

## Dependencies

Work can start independently. Completion follows task 01, which provides the
hosted samples and a complete Vet of the result.

## Risks

- Helpers that take the concrete repository need the base value, not the double.
- Concurrent orchestrator test changes can conflict or add a new embedding.

## Parallelism

`sequential`

## Inputs

- System design sections Cost model and Repository doubles.
- Current embedding declarations in `internal/orchestrator` test files.

## Results

All scenarios passed with 90 doubles converted. Attempt 1 receipts name the base
revision, but ran on the then uncommitted tree committed as `bbae69f521c1`.
The hosted expectation first asked for a lower sampled peak. No earlier Windows
samples exist to compare, so it now asks for no memory pressure in the samples.

```json
[
  {
    "id": "double-signature",
    "attempt": 1,
    "revision": "8a3cf62959271d07efe5d3abd9bb51fbc02a9721",
    "observed": "Misspelled, mismatched, and unforwarded overrides were rejected by name.",
    "digest": "3499ba102d390cc6b4d57ddf8289fcf8e4f1a81ebcf8db24a1eabd3e0264884a",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/repo-double.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/repo-double.txt": "46d98599f9eb5aac35da49a5c838ed5a502c8af6f3c5db6529dff85d62d2ad55"
    }
  },
  {
    "id": "embedding-guard",
    "attempt": 1,
    "revision": "8a3cf62959271d07efe5d3abd9bb51fbc02a9721",
    "observed": "The guard named a second embedding struct and an embedded double.",
    "digest": "3499ba102d390cc6b4d57ddf8289fcf8e4f1a81ebcf8db24a1eabd3e0264884a",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/repo-double.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/repo-double.txt": "46d98599f9eb5aac35da49a5c838ed5a502c8af6f3c5db6529dff85d62d2ad55"
    }
  },
  {
    "id": "compile-memory",
    "attempt": 1,
    "revision": "8a3cf62959271d07efe5d3abd9bb51fbc02a9721",
    "observed": "The test package compile peaked at 3.88 GiB, down from 17.5 GiB; 6608 passes, 13 skips, no failures.",
    "digest": "3499ba102d390cc6b4d57ddf8289fcf8e4f1a81ebcf8db24a1eabd3e0264884a",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/orchestrator-package.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/orchestrator-package.txt": "d6121637ac83e13da238645bb61b8d2383b120dce7158153a346450965a81f35"
    }
  },
  {
    "id": "double-signature",
    "attempt": 2,
    "revision": "ad22510c55c55d7c58a6aa2c24413c23e3853c0e",
    "observed": "Misspelled, mismatched, and unforwarded overrides were rejected by name.",
    "digest": "efed4de008c1a2dedb4a731fba2113aa37fa48c9f9d44bc56d177784c1d6781c",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/repo-double.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/repo-double.txt": "679da4fd9bb19614a1a3229694f0a07123f77dabaac79a88a5b9b4394fe5afc6"
    },
    "resolution": "Rerun or restated after review fixes changed inputs."
  },
  {
    "id": "embedding-guard",
    "attempt": 2,
    "revision": "ad22510c55c55d7c58a6aa2c24413c23e3853c0e",
    "observed": "The guard named a second embedding struct, an embedded double, and an embedding through an alias.",
    "digest": "efed4de008c1a2dedb4a731fba2113aa37fa48c9f9d44bc56d177784c1d6781c",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/repo-double.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/repo-double.txt": "679da4fd9bb19614a1a3229694f0a07123f77dabaac79a88a5b9b4394fe5afc6"
    },
    "resolution": "Rerun or restated after review fixes changed inputs."
  },
  {
    "id": "compile-memory",
    "attempt": 2,
    "revision": "bbae69f521c164c287a0fdc928dff5b6c034c7e7",
    "observed": "The test package compile peaked at 3.88 GiB, down from 17.5 GiB.",
    "digest": "efed4de008c1a2dedb4a731fba2113aa37fa48c9f9d44bc56d177784c1d6781c",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/orchestrator-package.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/orchestrator-package.txt": "e0afd19284dee9e33316a0dce08cb4048269409d082e89105669e556d206746e"
    },
    "resolution": "Rerun or restated after review fixes changed inputs."
  },
  {
    "id": "integrated-windows-vet",
    "attempt": 1,
    "revision": "ad22510c55c55d7c58a6aa2c24413c23e3853c0e",
    "observed": "Same orchestrator outcomes apart from 7 new guard tests; coverage 79.15% to 79.17%; Vet 166 s with at least 9.8 GiB free in samples.",
    "digest": "efed4de008c1a2dedb4a731fba2113aa37fa48c9f9d44bc56d177784c1d6781c",
    "verdict": "pass",
    "evidence": [
      "docs/plans/windows-vet-runtime/proof/hosted-shards.txt",
      "docs/plans/windows-vet-runtime/proof/hosted-vet.txt"
    ],
    "sha256": {
      "docs/plans/windows-vet-runtime/proof/hosted-shards.txt": "58c78c9e7b4a26488841da1f03e94aee779d53921af36a7fd48528339240726b",
      "docs/plans/windows-vet-runtime/proof/hosted-vet.txt": "89a462720fa8f2b84191f01e35ab0cc5463d528448cd1a1875a56a120a339e85"
    },
    "proof_kind": "hosted"
  }
]
```
