---
id: "01-bind-wake"
specification_version: 1
title: "Bind Office wakes to durable initial delivery"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-OFFICE-TASKS-001
acceptance_criteria:
  - AC-OFFICE-TASKS-001.16
  - AC-OFFICE-TASKS-001.17
system_design:
  - ../../specs/office/system-design/tasks-01.md
---

# Task 01: Bind Office wakes to durable initial delivery

## Summary

Keep one participant conversation across distinct wake attempts. Bind the
current run before any initial failure can be emitted.

## In scope

1. Start with the two-wake regression below. In the retained workspace branch
   of `startAgentOnExistingWorkspaceWithRequest`, pass the trusted run and
   bound turn to lifecycle after the start claim succeeds, before asynchronous
   dispatch. Use the existing adapter and execution synchronization. Ensure
   the losing start cannot mutate the winner's cause or identity. Cover
   workspace promotion in manager_launch.go and normal cold startup too.
2. Keep the existing initial prefix and append the Office run and turn to
   the generated execution suffix. Snapshot under the launch owner and use
   consistently in dispatch and persistence. Distinguish stale generated
   metadata from explicit caller admission. Preserve recovered IDs and
   reject incomplete Office identity before sending. Keep non-Office IDs
   unchanged. Do not relax SetInitialDeliverySubmissionID or SQL checks.
3. Refresh current and terminal cause including persisted metadata for that
   launch. Verify handleInitialPromptFailure reaches handleAgentFailed with
   the current cause even before beginExecutionPromptLocked. Retain the
   existing session verdict, stale event and retry guards.

## Out of scope

No new automatic retry, session reset, generic resume bypass, provider
changes, manual claim clearing or data migration.

## Acceptance

- Distinct wakes dispatch once each. Same-attempt replay cannot resend or overwrite.
- A permanent admission failure settles only its own claim, including when
  the session verdict arrives first.
- A supported Office retry retains history and cannot be failed by late events.

## Scenarios

```json
{"version":1,"inputs":[
  "apps/backend/internal/agent/runtime/lifecycle/activity_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/durable_adoption.go",
  "apps/backend/internal/agent/runtime/lifecycle/durable_adoption_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/events.go",
  "apps/backend/internal/agent/runtime/lifecycle/events_profile_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/execution_metadata.go",
  "apps/backend/internal/agent/runtime/lifecycle/execution_store.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_backend.go",
  "apps/backend/internal/agent/runtime/lifecycle/executor_backend_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/initial_delivery_persistence.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_events_dispatch_completion_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_events_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_identity_recovery_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_launch.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_launch_metadata_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_passthrough_resume_reuse_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_startup.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_startup_adoption_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/types.go",
  "apps/backend/internal/agent/runtime/lifecycle/manager_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/org_secret_resolution.go",
  "apps/backend/internal/agent/runtime/lifecycle/persistence.go",
  "apps/backend/internal/agent/runtime/lifecycle/prompt_completion_ownership_regressions_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/run_owner_persistence_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/session.go",
  "apps/backend/internal/agent/runtime/lifecycle/session_attachments_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/session_test.go",
  "apps/backend/internal/agent/runtime/lifecycle/shared_secret_resolution_test.go",
  "apps/backend/internal/backendapp/adapters.go",
  "apps/backend/internal/backendapp/adapters_delivery_submission_test.go",
  "apps/backend/internal/office/service/agent_error_session_verdict_test.go",
  "apps/backend/internal/office/service/base_test.go",
  "apps/backend/internal/office/service/failure_test.go",
  "apps/backend/internal/office/service/ceiling_deferred_settlement.go",
  "apps/backend/internal/office/service/event_subscribers.go",
  "apps/backend/internal/office/service/event_subscribers_run_output_test.go",
  "apps/backend/internal/office/service/failure.go",
  "apps/backend/internal/office/service/scheduler_runs.go",
  "apps/backend/internal/orchestrator/executor/executor.go",
  "apps/backend/internal/orchestrator/executor/executor_execute.go",
  "apps/backend/internal/orchestrator/executor/executor_mocks_test.go",
  "apps/backend/internal/orchestrator/executor/executor_resume_clone_transport_test.go",
  "apps/backend/internal/orchestrator/executor/executor_start_ownership_test.go",
  "apps/backend/internal/orchestrator/executor/executor_test.go",
  "apps/backend/internal/task/repository/sqlite/agent_delivery.go",
  "apps/backend/internal/orchestrator/ceiling_deferred_settlement_test.go",
  "apps/backend/internal/orchestrator/ceiling_replay_launch_invalid_test.go",
  "apps/backend/internal/orchestrator/event_handlers_streaming_test.go",
  "apps/backend/internal/orchestrator/task_operations_test.go"
],"scenarios":[
{"id":"retained","ac":["AC-OFFICE-TASKS-001.16"],"owner":"01-bind-wake","setup":"Retain a durable execution, generation, session and one settled instruction","action":"Start a different Office run and turn with changed text, then replay each attempt","expected":"Two immutable rows, one dispatch per wake and no duplicate on replay or recovery","check":"Go executor and lifecycle tests for retained admission and adoption","surfaces":[],"risk":"high","cadence":"early"},
{"id":"settlement","ac":["AC-OFFICE-TASKS-001.17"],"owner":"01-bind-wake","setup":"Claim a second run on a session with an earlier terminal cause","action":"Force same-ID different bytes before dispatch, deliver FAILED and agent failure in both orders, then retry via Office and replay the old failure","expected":"No conflicting send, exact claim failed with reason, history retained and successor receives one instruction","check":"Go lifecycle failure event and Office service persisted run verdict integration tests","surfaces":[],"cadence":"focused"}
]}
```

## Verification

The CI follow-up uses the production turn service in the Office launch and
deferred replay fixtures. It checks that the launch carries a persisted turn
and that a workspace failure settles the claimed Office run.

The fixup reproduces a delayed initial dispatch using the previous wake
reservation. The replacement invalidates the reservation before SQL admission
and transport. TestReuseExistingAdoptsWithoutInitialize reattaches to a peer
with an Office wake submission and checks that no ACP action is sent.

First run TestOfficeWakeRetainedExecutionDelivery in session_attachments_test.go
against the original implementation. Require the second wake to hit the
reported conflict, then verify both stored payloads and agent calls after
the fix. Extend TestInitialPromptDeliverySubmissionIDSeparatesAuthorizedLaunchAttempts
for identical text across distinct wakes, explicit admission precedence,
legacy adoption after restart and same-attempt stability. Use TestExistingWorkspaceStart_OnlyWinningOfficeWakeBinds for two
contending starts and retain the explicit admission ordering check. The losing start must leave the winning identity intact.

In TestOfficeWakeAdmissionFailureSettlement in agent_error_session_verdict_test.go,
use the same event fields captured by the lifecycle regression. Read back
the exact failed run, error, unchanged earlier record and subsequent claim.
Exercise the Office inbox Mark fixed path, tick the scheduler and assert one
start call with the retry instruction. Verify the prior conversation remains
readable. The scheduler uses a mock task starter. The lifecycle regression
separately verifies delivery through the agentctl transport. Duplicate the stale failure after retry. Pause, reassignment
and direct UI entry do not change scheduler eligibility in this fix.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/agent/runtime/lifecycle ./internal/orchestrator/executor ./internal/office/service ./internal/backendapp -run '^(TestOfficeWake.*|TestReuseExistingAdoptsWithoutInitialize|TestInitialPromptDeliverySubmissionID.*|TestExistingWorkspaceStart_.*|TestOfficeWakeAdmissionFailureSettlement|TestAgentErrorSessionVerdict_.*|TestResumedOfficeWake.*|TestPromoteWorkspaceExecutionRebindsAndPersistsSelectedProfile|TestLifecycleAdapterExposesInitialDeliverySubmissionBinding|Test.*CausingRun.*|TestAutomationRunIDForLaunch|TestLaunchPreparedSession_(ExistingWorkspace_.*|Success|CommandlessExistingWorkspace_PromotesBeforeStart)|TestInitialPromptFailure.*)$')
(cd apps/backend && go test -trimpath -tags fts5 -count=1 ./internal/orchestrator ./internal/orchestrator/executor -run '^(TestCeilingReplayWorkspaceFailureFailsBoundOfficeRunAndClearsDeferral|TestStartTaskWithLaunchContextPassesCausingRunID|TestExistingWorkspaceStart_.*|TestLaunchPreparedSession_(ExistingWorkspace_.*|Success|CommandlessExistingWorkspace_PromotesBeforeStart))$')
(cd apps/backend && golangci-lint run --enable-only nestif --new-from-rev="$(git merge-base HEAD origin/main)" ./internal/orchestrator/executor)
git diff --check
```

## Changed files

- `apps/backend/internal/agent/runtime/lifecycle/durable_adoption.go`
- `apps/backend/internal/agent/runtime/lifecycle/durable_adoption_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/events.go`
- `apps/backend/internal/agent/runtime/lifecycle/execution_metadata.go`
- `apps/backend/internal/agent/runtime/lifecycle/execution_store.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_identity_recovery_test.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_launch.go`
- `apps/backend/internal/agent/runtime/lifecycle/org_secret_resolution.go`
- `apps/backend/internal/agent/runtime/lifecycle/session_attachments_test.go`
- `apps/backend/internal/backendapp/adapters.go`
- `apps/backend/internal/backendapp/adapters_delivery_submission_test.go`
- `apps/backend/internal/office/service/agent_error_session_verdict_test.go`
- `apps/backend/internal/orchestrator/executor/executor.go`
- `apps/backend/internal/orchestrator/executor/executor_execute.go`
- `apps/backend/internal/orchestrator/executor/executor_start_ownership_test.go`

## Dependencies

None.

## Risks

A fresh random ID on replay masks conflicting payloads. A stale terminal
cause can misdirect settlement. Keep exact identity checks enabled.

## Parallelism

sequential

## Inputs

[Office tasks](../../specs/office/requirements/tasks.md) and
[Wake delivery](../../specs/office/system-design/tasks-01.md#wake-delivery).
Reuse the existing Office verdict and lifecycle dispatch fixtures.

## Results

```json
[
  {
    "id": "retained",
    "attempt": 1,
    "revision": "857d68cecb96d7652d1d2504658c193cb7779fa9+working-tree",
    "digest": "baseline before production edits",
    "observed": "The initial SQLite regression reproduced the reported conflict at the second wake before the fix.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/office-wake-800d6c335b69/red.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-wake-800d6c335b69/red.txt": "ef698e0a95e6d4331c35471a77fdf1d8db31a8436a5a7738976e8359f96e1b41"
    }
  },
  {
    "id": "retained",
    "attempt": 2,
    "revision": "857d68cecb96d7652d1d2504658c193cb7779fa9+working-tree",
    "digest": "4c0bbf85d5374f94dba2fbe75f067d0b8516492c225c80f04798f43fae4e277b",
    "observed": "Both prompts reached agentctl, but the simulated completion left a generation pending and suppressed the failure event.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/office-wake-800d6c335b69/green.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-wake-800d6c335b69/green.txt": "c5da711cf815d7c8220559a4399f0dc97ac4c903bce00d4662dec7b48cd9f5ae"
    },
    "resolution": "Scoped the generated identity and bound the winning Office wake."
  },
  {
    "id": "settlement",
    "attempt": 1,
    "revision": "857d68cecb96d7652d1d2504658c193cb7779fa9+working-tree",
    "digest": "4c0bbf85d5374f94dba2fbe75f067d0b8516492c225c80f04798f43fae4e277b",
    "observed": "Office fixture lacked the message table.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/office-wake-800d6c335b69/green.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-wake-800d6c335b69/green.txt": "c5da711cf815d7c8220559a4399f0dc97ac4c903bce00d4662dec7b48cd9f5ae"
    }
  },
  {
    "id": "settlement",
    "attempt": 2,
    "revision": "857d68cecb96d7652d1d2504658c193cb7779fa9+working-tree",
    "digest": "850f6030519c0fca4439f69feb9ee5a240a144bfd8628953494b1f383286fe6a",
    "observed": "Status values matched but the assertion compared string and RunStatus types.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/office-wake-800d6c335b69/check.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-wake-800d6c335b69/check.txt": "45cfca53c6d6d193072344c56370e73ac227d0f04cd47381e10a3c5b40acbd64"
    },
    "resolution": "Reused the Office message table fixture."
  },
  {
    "id": "retained",
    "attempt": 3,
    "revision": "857d68cecb96d7652d1d2504658c193cb7779fa9+working-tree",
    "digest": "800d6c335b6945474fd8635cdb9f71044f4a1abfa87d023dad066a16e7642b78",
    "observed": "Focused Go command in Verification passed. Two wakes reached mock agentctl once each. SQLite preserved both payloads. Replay and conflict produced no extra send. The failure carried the current run and turn. Legacy adoption and competing start checks passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/office-wake-800d6c335b69/final.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-wake-800d6c335b69/final.txt": "162d68a395c5af31894d28bacb2268c27cdb97e1f895788eb53a30b3053101c9"
    },
    "resolution": "Completed both generations through the lifecycle event handler before injecting a pre-dispatch failure."
  },
  {
    "id": "settlement",
    "attempt": 3,
    "revision": "857d68cecb96d7652d1d2504658c193cb7779fa9+working-tree",
    "digest": "800d6c335b6945474fd8635cdb9f71044f4a1abfa87d023dad066a16e7642b78",
    "observed": "Focused Go command in Verification passed. Both event orders failed the claimed run with the recorded reason. Mark fixed produced a claimable retry for the same task. History remained readable and late failure left the successor claimed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/office-wake-800d6c335b69/final.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-wake-800d6c335b69/final.txt": "162d68a395c5af31894d28bacb2268c27cdb97e1f895788eb53a30b3053101c9"
    },
    "resolution": "Compared typed run statuses and seeded the assigned participant."
  },
  {
    "id": "retained",
    "attempt": 4,
    "revision": "5bb281b4f3bab652a8120e2f534604cf789f4515+working-tree",
    "digest": "baseline before PR fixup",
    "observed": "The superseded reservation reached transport after replacement.",
    "verdict": "fail",
    "evidence": [
      "~/.cache/kdev-control/runs/office-wake-pr-6094-2479f2098530/red.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-wake-pr-6094-2479f2098530/red.txt": "02c1806b3925e913dfa9f0bd3063d88df33f974703d13ccff459f596aa47e8f5"
    },
    "resolution": "Added a delayed dispatch regression during PR review."
  },
  {
    "id": "retained",
    "attempt": 5,
    "revision": "5bb281b4f3bab652a8120e2f534604cf789f4515+working-tree",
    "digest": "2479f2098530434f16617f4c7eaadcc13b9f39d2b5de7f0a86ba5e56f8e50a6a",
    "observed": "The focused suite passed. Replacement was refused during admission, a superseded reservation sent nothing, and reattachment preserved the Office submission with zero ACP actions.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/office-wake-pr-6094-2479f2098530/final-local.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-wake-pr-6094-2479f2098530/final-local.txt": "03f5de56a55a30319c66323aec6a289142f81d20f764a3f469ae03b5af433872"
    },
    "resolution": "Fenced reservation, admission and send against a wake binding."
  },
  {
    "id": "settlement",
    "attempt": 4,
    "revision": "5bb281b4f3bab652a8120e2f534604cf789f4515+working-tree",
    "digest": "2479f2098530434f16617f4c7eaadcc13b9f39d2b5de7f0a86ba5e56f8e50a6a",
    "observed": "The focused suite passed. Both event orders settled the exact run. Mark fixed produced one scheduler task-starter invocation with the retry run ID and original task scope. History remained readable and the stale failure left the retry claimed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/office-wake-pr-6094-2479f2098530/final-local.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-wake-pr-6094-2479f2098530/final-local.txt": "03f5de56a55a30319c66323aec6a289142f81d20f764a3f469ae03b5af433872"
    },
    "resolution": "Ran the scheduler with an executor fixture and asserted the emitted launch instruction."
  },
  {
    "id": "retained",
    "attempt": 6,
    "revision": "34524ca69590110ea68bac36af4bfb97764316c4+working-tree",
    "digest": "e7108c99f115dccf9e1e3c0054c92f3c527ca5a734ac4ecd2474beeb0dfb8234",
    "observed": "The focused suite passed, including the two original CI failures. Cold Office launch forwarded a bound turn and commandless workspace promotion received the prepared description before full launch. Stale dispatch and reattachment regressions passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/office-wake-ci-6094-e7108c99f115/focused-suite.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-wake-ci-6094-e7108c99f115/focused-suite.txt": "a84cdd61ad6e6e512e05c450ee10819ae7e9ad83c43e87428c4dbca7a4d56649"
    },
    "resolution": "Restored the original non-Office preparation order and supplied a bound turn to the cold Office launch fixture."
  },
  {
    "id": "settlement",
    "attempt": 5,
    "revision": "34524ca69590110ea68bac36af4bfb97764316c4+working-tree",
    "digest": "e7108c99f115dccf9e1e3c0054c92f3c527ca5a734ac4ecd2474beeb0dfb8234",
    "observed": "The focused suite passed after restoring workspace promotion ordering. Both failure event orders and scheduler retry passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/office-wake-ci-6094-e7108c99f115/focused-suite.txt"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-wake-ci-6094-e7108c99f115/focused-suite.txt": "a84cdd61ad6e6e512e05c450ee10819ae7e9ad83c43e87428c4dbca7a4d56649"
    },
    "resolution": "Restored the original non-Office preparation order and supplied a bound turn to the cold Office launch fixture."
  },
  {
    "id": "retained",
    "attempt": 7,
    "revision": "cd75c8726807e3494513b3caef881bff71d2787b+working-tree",
    "digest": "4dbbde5b59b652de1b372dd6a46255d59f4c30e42e5c71d6aa2dba5493f20aeb",
    "observed": "The cold Office launch forwarded a persisted turn for the correct session. Retained workspace and promotion tests passed. The focused nestif check passed.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/office-wake-ci-6094-4dbbde5b59b6/6094-round3-tests.log",
      "~/.cache/kdev-control/runs/office-wake-ci-6094-4dbbde5b59b6/6094-round3-nestif.log",
      "~/.cache/kdev-control/runs/office-wake-ci-6094-4dbbde5b59b6/6094-ci-fix-local.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-wake-ci-6094-4dbbde5b59b6/6094-round3-tests.log": "41d92dfa80cbe917afe3436340d679fbc36cc4e5248b85288a9d36b9a9b1bc3d",
      "~/.cache/kdev-control/runs/office-wake-ci-6094-4dbbde5b59b6/6094-round3-nestif.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/office-wake-ci-6094-4dbbde5b59b6/6094-ci-fix-local.log": "a84cdd61ad6e6e512e05c450ee10819ae7e9ad83c43e87428c4dbca7a4d56649"
    },
    "resolution": "Wired the turn service into the failing orchestrator fixtures and extracted the existing workspace description update."
  },
  {
    "id": "settlement",
    "attempt": 6,
    "revision": "cd75c8726807e3494513b3caef881bff71d2787b+working-tree",
    "digest": "4dbbde5b59b652de1b372dd6a46255d59f4c30e42e5c71d6aa2dba5493f20aeb",
    "observed": "The deferred Office replay settled the bound run and cleared its deferral when workspace setup failed. The earlier Office retry and stale-event evidence still applies.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/office-wake-ci-6094-4dbbde5b59b6/6094-round3-tests.log",
      "~/.cache/kdev-control/runs/office-wake-ci-6094-4dbbde5b59b6/6094-round3-nestif.log",
      "~/.cache/kdev-control/runs/office-wake-ci-6094-4dbbde5b59b6/6094-ci-fix-local.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/office-wake-ci-6094-4dbbde5b59b6/6094-round3-tests.log": "41d92dfa80cbe917afe3436340d679fbc36cc4e5248b85288a9d36b9a9b1bc3d",
      "~/.cache/kdev-control/runs/office-wake-ci-6094-4dbbde5b59b6/6094-round3-nestif.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "~/.cache/kdev-control/runs/office-wake-ci-6094-4dbbde5b59b6/6094-ci-fix-local.log": "a84cdd61ad6e6e512e05c450ee10819ae7e9ad83c43e87428c4dbca7a4d56649"
    },
    "resolution": "Wired the turn service into the failing orchestrator fixtures and extracted the existing workspace description update."
  }
]
```
