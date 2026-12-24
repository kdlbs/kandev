---
id: "03-native"
specification_version: 1
title: "Codex turn coverage and late ownership"
status: done
wave: 3
depends_on: ["01-acceptance"]
finishes_after: []
plan: plan.md
requirements:
  - REQ-COSTS-CONVERSATION-USAGE-005
acceptance_criteria:
  - AC-COSTS-CONVERSATION-USAGE-005.3
system_design:
  - ../../specs/costs/system-design/conversation-usage.md
---

# Task 03: Codex turn coverage and late ownership

## Summary

Persist execution bindings on dispatch, start and child spawn. Pass typed candidates from notification dispatch through generation filtering and bus to atomic selection. Preserve ACP estimates. Trace every rejection with redacted reasons.

## In scope

- Omit baseline, reorder completion and totals, inject stale old=110, malformed or partial response, invalid delta, real zero and race response against verified fallback across restart.
- Interrupt, retry and switch session, replay root and child after terminal and before binding, expire or overflow unresolved data. Exercise codex-acp last request separately.

## Out of scope

No changes to OpenCode pricing or transcript import. Follow the isolation limits in [the plan](plan.md).

## Acceptance

- No evidence leaves a gap. Verified late final yields estimated 40 once. Invalid candidates never latch. Partial valid responses remain exclusive. For input 21856508 with cached 21622839 record 233669 uncached, output 31950 includes reasoning 1102. Thread total 21888458 proves no turn or price.
- Reload original task, turn, session, model and step/run with direct and child split once. No unrelated active turn fallback. Missing binding reported. ACP remains partial.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6031.json",
    "apps/backend/cmd/usage-reconcile/main.go",
    "apps/backend/internal/agent/runtime/agentctl/control.go",
    "apps/backend/internal/agent/runtime/lifecycle/container.go",
    "apps/backend/internal/agent/runtime/lifecycle/docker_launch.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_docker.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_sprites_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_ssh_operations.go",
    "apps/backend/internal/agent/runtime/lifecycle/executor_standalone.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/manager_events_test.go",
    "apps/backend/internal/agentctl/server/adapter/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_prompt.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/load_burst_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_counter_recovery_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_hostpath_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/config.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/usage_identity.go",
    "apps/backend/internal/agentctl/server/adapter/transport/shared/usage_identity_test.go",
    "apps/backend/internal/agentctl/server/config/config.go",
    "apps/backend/internal/agentctl/server/instance/instance.go",
    "apps/backend/internal/agentctl/server/instance/manager.go",
    "apps/backend/internal/agentctl/server/instance/manager_usage_identity_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/manager_usage_identity_test.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/analytics/repository/sqlite/live_usage_recovery_integration_test.go",
    "apps/backend/internal/analytics/repository/sqlite/live_usage_recovery_test.go",
    "apps/backend/internal/common/usagecorrection/types.go",
    "apps/backend/internal/costs/reconcile/apply.go",
    "apps/backend/internal/costs/reconcile/projection.go",
    "apps/backend/internal/costs/reconcile/reconciliation.go",
    "apps/backend/internal/costs/reconcile/reconciliation_postgres_test.go",
    "apps/backend/internal/costs/reconcile/reconciliation_round2_test.go",
    "apps/backend/internal/costs/reconcile/reconciliation_test.go",
    "apps/backend/internal/db/sqlguard/exemptions.json",
    "apps/backend/internal/office/costs/budgets.go",
    "apps/backend/internal/office/models/models.go",
    "apps/backend/internal/office/repository/sqlite/base.go",
    "apps/backend/internal/office/repository/sqlite/base_migrations.go",
    "apps/backend/internal/office/repository/sqlite/costs.go",
    "apps/backend/internal/office/repository/sqlite/usage_recovery.go",
    "apps/backend/internal/office/service/event_subscribers.go",
    "apps/backend/internal/office/service/service.go",
    "apps/backend/internal/office/service/usage_recovery.go",
    "apps/backend/internal/office/service/usage_recovery_test.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming.go",
    "apps/backend/internal/orchestrator/event_handlers_streaming_test.go",
    "apps/backend/internal/orchestrator/native_usage_binding.go",
    "apps/backend/internal/orchestrator/native_usage_recovery_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_live_acceptance_test.go",
    "apps/backend/internal/persistence/storeconformance/upgrade_test.go",
    "apps/backend/internal/task/models/usage_event.go",
    "apps/backend/internal/task/repository/sqlite/task_transfer_projection_catalog.go",
    "apps/backend/internal/task/repository/sqlite/usage_corrections_overlay.go",
    "apps/backend/internal/task/repository/sqlite/usage_corrections_read.go",
    "apps/backend/internal/task/repository/sqlite/usage_events.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_acceptance.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_migrations.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_recovery_schema.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_schema.go",
    "apps/backend/internal/task/repository/sqlite/usage_events_unique.go",
    "apps/backend/internal/task/repository/sqlite/usage_recovery_store.go",
    "apps/backend/internal/task/repository/sqlite/usage_spend.go",
    "apps/backend/internal/task/repository/sqlite/usage_totals.go",
    "apps/backend/internal/task/repository/sqlite/usage_write_staging.go",
    "apps/backend/internal/task/usage/build.go",
    "apps/backend/internal/task/usage/decode.go",
    "apps/backend/internal/task/usage/metrics.go",
    "apps/backend/internal/task/usage/validate.go",
    "apps/backend/internal/task/usage/writer.go",
    "apps/backend/internal/task/usage/writer_integration_test.go",
    "apps/backend/internal/task/usage/writer_test.go",
    "apps/web/e2e/tests/chat/conversation-usage-helpers.ts",
    "apps/web/e2e/tests/chat/live-usage-recovery-real.spec.ts",
    "apps/web/e2e/tests/chat/live-usage-recovery.spec.ts",
    "apps/web/e2e/tests/chat/mobile-live-usage-recovery-real.spec.ts",
    "apps/web/e2e/tests/chat/mobile-live-usage-recovery.spec.ts",
    "docs/decisions/2026-12-19-accepted-usage.md",
    "docs/public/coverage.json",
    "docs/public/index.md",
    "docs/public/meta.json",
    "docs/public/usage-reconciliation.md",
    "docs/specs/costs/requirements/conversation-usage.md",
    "docs/specs/costs/system-design/conversation-usage.md"
  ],
  "scenarios": [
    {
      "id": "selection",
      "owner": "03-native",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-005.3"
      ],
      "setup": "Replay both app-server notification methods using the 100 to 140 control in the plan",
      "action": "Omit baseline, reorder completion and totals, inject stale old=110, malformed or partial response, invalid delta, real zero and race response against verified fallback across restart",
      "expected": "No evidence leaves a gap. Verified late final yields estimated 40 once. Invalid candidates never latch. Partial valid responses remain exclusive. For input 21856508 with cached 21622839 record 233669 uncached, output 31950 includes reasoning 1102. Thread total 21888458 proves no turn or price.",
      "check": "TestNativeUsageRecovery via the Go command below. Retain sanitized test output and independent before/after state.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "binding",
      "owner": "03-native",
      "ac": [
        "AC-COSTS-CONVERSATION-USAGE-005.3"
      ],
      "setup": "Bind analysis, implement, review, correction, child and renewed PR turns on different models",
      "action": "Interrupt, retry and switch session, replay root and child after terminal and before binding, expire or overflow unresolved data. Exercise codex-acp last request separately",
      "expected": "Reload original task, turn, session, model and step/run with direct and child split once. No unrelated active turn fallback. Missing binding reported. ACP remains partial.",
      "check": "TestNativeUsageRecoveryOwnership via the Go command below. Retain sanitized test output and independent before/after state.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Route both methods through adapter dispatch, lifecycle manager_events.go and
the real orchestrator handler. Replay with generation zero, a missing generation
map and a stale resume. Switch session and model before delayed child completion.
Check the recorded child and root ownership and assert the next turn is untouched.

Use synthetic inputs only. Capture red then green and verify actual test discovery. Nonvisual checks inspect typed output and persisted state where applicable. Use KANDEV_TEST_POSTGRES_DSN only for a fresh disposable database.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -race -count=1 -v ./internal/agentctl/server/adapter/transport/codexappserver ./internal/agent/runtime/lifecycle ./internal/agentctl/server/adapter/transport/acp ./internal/orchestrator -run 'TestNativeUsageRecovery|TestNativeUsageRecoveryOwnership|TestUsageObservationUsesItsPromptGenerationTurnID|TestDelayedUsageRetains|TestDelayedChildUsageRetains|TestFallbackUsage|TestCodexDialect_(MarksTypedUsageEstimated|LeavesNilUsageAlone)|TestNormalizeRawResponseUsage|TestRawResponsesRemainDistinct|TestTokenUsageReplayBaseline|TestCounterResetDoesNotCreateSpend')
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/activity.go`
- `apps/backend/internal/agentctl/server/adapter/transport/codexappserver/usage_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex.go`
- `apps/backend/internal/orchestrator/event_handlers_streaming.go`
- `apps/backend/internal/orchestrator/native_usage_recovery_test.go`
- `apps/backend/internal/task/usage/validate.go`
- `apps/backend/internal/task/repository/sqlite/usage_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/events.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/manager_events_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/usage_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/dialect_codex_test.go`

## Dependencies

01-acceptance

## Risks

A late child can charge the next Review turn.

## Parallelism

sequential

## Inputs

[Conversation usage](../../specs/costs/system-design/conversation-usage.md) and [fixture notes](plan.md#analysis-evidence). Include new implementation files in the manifest before verification.

## Results

Review corrections verified on the current working tree. Attempts 1 are the independent red findings; attempts 2 are the first green runs; attempts 3 are the round-2 review-correction runs with fresh evidence.

```json
[
  {
    "id": "selection",
    "attempt": 1,
    "revision": "35e7a8b40b4f before review corrections",
    "digest": "Historical red run before review corrections: 03-native/selection",
    "observed": "Codex late predecessor snapshots charged the combined interval to the last turn, and mixed fallback/response modes could both contribute under distinct IDs.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt": "fd02b309c9ccdb5859292f8fd12e4d9829890ede297d6e62ca12e7dc079d595c"
    },
    "verdict": "fail"
  },
  {
    "id": "selection",
    "attempt": 2,
    "revision": "35e7a8b40b4f with review-correction working tree changes",
    "digest": "05645a97156a5dc10cd2a50b12b699e749ea111df64d178030231d414b405f59",
    "observed": "Native usage recovery, late predecessor boundary seeding, raw response validation, delayed attribution, and fallback tests passed; exclusive persisted native turn mode rejects competing response/fallback rows at the acceptance boundary. Reviewer regression tests also pass.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task03-native.txt",
      "docs/plans/live-usage-recovery/evidence/reviewer-recheck.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task03-native.txt": "9a26a5a55d060e8be18a0a7c7a92b247bc47338062691667330104eeabc64ecd",
      "docs/plans/live-usage-recovery/evidence/reviewer-recheck.txt": "7615bf1fed5eb8d2cb21bb8c4cbe6e06f62400d7e8caf011ea41142bac14046b"
    },
    "verdict": "pass",
    "resolution": "Require ordered predecessor finality, seed the successor boundary from the verified late final, reject invalid/partial component snapshots, and commit one exclusive mode per native turn."
  },
  {
    "id": "binding",
    "attempt": 1,
    "revision": "35e7a8b40b4f before review corrections",
    "digest": "Historical red run before review corrections: 03-native/binding",
    "observed": "Orchestrator binding fell back to an unrelated active turn and pending observations lived only in RAM.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/review-red-findings.txt": "fd02b309c9ccdb5859292f8fd12e4d9829890ede297d6e62ca12e7dc079d595c"
    },
    "verdict": "fail"
  },
  {
    "id": "binding",
    "attempt": 2,
    "revision": "35e7a8b40b4f with review-correction working tree changes",
    "digest": "05645a97156a5dc10cd2a50b12b699e749ea111df64d178030231d414b405f59",
    "observed": "Native ownership, persisted pending restart recovery, expiry gap, and no-active-turn fallback tests passed; child/parent/model/prompt-generation bindings are validated and pending work is loaded from durable storage in bounded pages.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task03-native.txt",
      "docs/plans/live-usage-recovery/evidence/reviewer-recheck.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task03-native.txt": "9a26a5a55d060e8be18a0a7c7a92b247bc47338062691667330104eeabc64ecd",
      "docs/plans/live-usage-recovery/evidence/reviewer-recheck.txt": "7615bf1fed5eb8d2cb21bb8c4cbe6e06f62400d7e8caf011ea41142bac14046b"
    },
    "verdict": "pass",
    "resolution": "Persist immutable turn/child/step/model bindings, remove active-turn fallback, persist pending observations with expiry and recovery on restart/binding."
  },
  {
    "id": "selection",
    "attempt": 3,
    "revision": "e2e8f4c06106 with round-2 review corrections merged onto origin/main 9cec5ae6671b",
    "digest": "bc0373035a68945fb2c91a26bfa34374a0c18376a3922d69e1f0e680c95ac2ab",
    "observed": "Round-2 correction: app-server snapshots require ordered verified predecessor boundaries, immediate predecessor seeding, monotonic snapshots and delayed final settlement after completion; incomplete responses never prove a turn. Codex app-server suite passed with race and reviewer TestAdjacentSuccessors/TestReviewLate passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task03-round2-native.txt",
      "docs/plans/live-usage-recovery/evidence/reviewer-round2-recheck.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task03-round2-native.txt": "0bb41b11ac7ebf074a0cb03840293e22a3e760dd2a858960589c2c2fbe6a5b3f",
      "docs/plans/live-usage-recovery/evidence/reviewer-round2-recheck.txt": "82a674e2f76338b9963ff5652c8ae4ac494772023aabe4d050ddeeb89eab2524"
    },
    "verdict": "pass",
    "resolution": "Replace mutable baseline seeding with ordered per-turn verified boundaries and monotonic final validation."
  },
  {
    "id": "binding",
    "attempt": 3,
    "revision": "e2e8f4c06106 with round-2 review corrections merged onto origin/main 9cec5ae6671b",
    "digest": "bc0373035a68945fb2c91a26bfa34374a0c18376a3922d69e1f0e680c95ac2ab",
    "observed": "Round-2 correction: native replay keys use provider account/epoch, thread, turn and response identity independent of task/session, with persisted provider columns; orchestrator publish retries record a gap and fence cumulative high water, and pending binding recovery passes. Orchestrator native tests and reviewer round-2 checks passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/task03-round2-native.txt",
      "docs/plans/live-usage-recovery/evidence/reviewer-round2-recheck.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/task03-round2-native.txt": "0bb41b11ac7ebf074a0cb03840293e22a3e760dd2a858960589c2c2fbe6a5b3f",
      "docs/plans/live-usage-recovery/evidence/reviewer-round2-recheck.txt": "82a674e2f76338b9963ff5652c8ae4ac494772023aabe4d050ddeeb89eab2524"
    },
    "verdict": "pass",
    "resolution": "Use canonical provider replay identities, persist account/epoch binding, and fence cumulative counters when publishing admission fails."
  },
  {
    "id": "selection",
    "attempt": 4,
    "revision": "ae3b2aeea13f plus continuation changes",
    "digest": "871d0726bdd71fb21345791b548f6a2496af1c893ebdb2a0835552908b3d1c9c",
    "observed": "Codex response and fallback selection passed. A successor with an unproved start was withheld in both orderings. Wire integer precision and redacted late-boundary diagnostics passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/continuation-codex.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-adversarial.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/continuation-codex.txt": "18040f1154feb3446878095244594866c73a9ca207449e05b6baa194e8a2e918",
      "docs/plans/live-usage-recovery/evidence/continuation-adversarial.txt": "f092efdfb7cfd763a74ad94d824280c0fb09b763994973571e77b2d479313cbd"
    },
    "verdict": "pass",
    "resolution": "Rechecked the owning scenario on the integrated branch and retained the earlier attempts."
  },
  {
    "id": "binding",
    "attempt": 4,
    "revision": "ae3b2aeea13f plus continuation changes",
    "digest": "871d0726bdd71fb21345791b548f6a2496af1c893ebdb2a0835552908b3d1c9c",
    "observed": "Orchestrator native turn binding, pending recovery and expiry passed. The adapter and lifecycle recheck confirmed an unknown prior turn does not inherit the active model, generation or Kandev turn.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/continuation-codex.txt",
      "docs/plans/live-usage-recovery/evidence/continuation-adversarial.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/continuation-codex.txt": "18040f1154feb3446878095244594866c73a9ca207449e05b6baa194e8a2e918",
      "docs/plans/live-usage-recovery/evidence/continuation-adversarial.txt": "f092efdfb7cfd763a74ad94d824280c0fb09b763994973571e77b2d479313cbd"
    },
    "verdict": "pass",
    "resolution": "Rechecked the owning scenario on the integrated branch and retained the earlier attempts."
  },
  {
    "id": "selection",
    "attempt": 5,
    "revision": "9ec09dabcde8 plus PR review fixes",
    "digest": "df9ba0a7773050abb81a6cf06c8d9a765174525ef263ed904a68e285e76d1066",
    "observed": "Codex response selection, same-turn boundaries, replay, and fallback validation passed.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt": "acc20146faeaa3ab0d972aa3ac67161f00ad55f03cbeac02d0483a82bcacc3ed"
    },
    "verdict": "pass",
    "resolution": "Rechecked the affected behavior after addressing PR review."
  },
  {
    "id": "binding",
    "attempt": 5,
    "revision": "9ec09dabcde8 plus PR review fixes",
    "digest": "df9ba0a7773050abb81a6cf06c8d9a765174525ef263ed904a68e285e76d1066",
    "observed": "Native binding and recovery fixtures passed, including acknowledged staging and preservation of an unknown child model.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt": "acc20146faeaa3ab0d972aa3ac67161f00ad55f03cbeac02d0483a82bcacc3ed"
    },
    "verdict": "pass",
    "resolution": "Rechecked the affected behavior after addressing PR review."
  },
  {
    "id": "selection",
    "attempt": 6,
    "revision": "0e6288bfd77e plus Office notification recovery",
    "digest": "ada00ba006baa6d50fe814865d51aa0bb564438a63c9dbf273f8d9b1a7649c23",
    "observed": "Codex response selection, same-turn boundaries, replay, and fallback validation passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt": "acc20146faeaa3ab0d972aa3ac67161f00ad55f03cbeac02d0483a82bcacc3ed",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c"
    },
    "verdict": "pass",
    "resolution": "Rechecked the Office settlement notification and carried forward the prior scenario evidence."
  },
  {
    "id": "binding",
    "attempt": 6,
    "revision": "0e6288bfd77e plus Office notification recovery",
    "digest": "ada00ba006baa6d50fe814865d51aa0bb564438a63c9dbf273f8d9b1a7649c23",
    "observed": "Native binding and recovery fixtures passed, including acknowledged staging and preservation of an unknown child model. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt": "acc20146faeaa3ab0d972aa3ac67161f00ad55f03cbeac02d0483a82bcacc3ed",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c"
    },
    "verdict": "pass",
    "resolution": "Rechecked the Office settlement notification and carried forward the prior scenario evidence."
  },
  {
    "id": "selection",
    "attempt": 7,
    "revision": "d33807e6552b plus the cumulative admission-fence fix",
    "digest": "539d647700860a13c9e039ba9e75f5fbb11c5e0f69f9a03cf85c0502193e1730",
    "observed": "Codex response selection, same-turn boundaries, replay, and fallback validation passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt": "acc20146faeaa3ab0d972aa3ac67161f00ad55f03cbeac02d0483a82bcacc3ed",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64"
    },
    "verdict": "pass",
    "resolution": "Rechecked the admission gap, stale counter endpoint, recovery and existing focused usage behavior. Earlier scenario evidence is retained."
  },
  {
    "id": "binding",
    "attempt": 7,
    "revision": "d33807e6552b plus the cumulative admission-fence fix",
    "digest": "539d647700860a13c9e039ba9e75f5fbb11c5e0f69f9a03cf85c0502193e1730",
    "observed": "Native binding and recovery fixtures passed, including acknowledged staging and preservation of an unknown child model. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt": "acc20146faeaa3ab0d972aa3ac67161f00ad55f03cbeac02d0483a82bcacc3ed",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64"
    },
    "verdict": "pass",
    "resolution": "Rechecked the admission gap, stale counter endpoint, recovery and existing focused usage behavior. Earlier scenario evidence is retained."
  },
  {
    "id": "selection",
    "attempt": 8,
    "revision": "58fc34347373 merged with 443305d47a31 and the SSO fixture resolution",
    "digest": "cd287f63caac568ebea443fb0e3148878e5cc08880eba1227b847e2b2d9a3d0d",
    "observed": "Codex response selection, same-turn boundaries, replay, and fallback validation passed. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt": "acc20146faeaa3ab0d972aa3ac67161f00ad55f03cbeac02d0483a82bcacc3ed",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt": "9ab25a0ab7e9ca3fa71a4a53c9bb1219c14c4bb04a47837fad349712d84e104b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the merged SSO fixture, Codex native usage and provider replacement. The earlier scenario evidence is retained."
  },
  {
    "id": "binding",
    "attempt": 8,
    "revision": "58fc34347373 merged with 443305d47a31 and the SSO fixture resolution",
    "digest": "cd287f63caac568ebea443fb0e3148878e5cc08880eba1227b847e2b2d9a3d0d",
    "observed": "Native binding and recovery fixtures passed, including acknowledged staging and preservation of an unknown child model. Office retry settlement emitted one cost notification.",
    "evidence": [
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt"
    ],
    "sha256": {
      "docs/plans/live-usage-recovery/evidence/pr-fixup-codex.txt": "acc20146faeaa3ab0d972aa3ac67161f00ad55f03cbeac02d0483a82bcacc3ed",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-office-notification.txt": "952bb173d75f8bbf36d343eb229090c43cfcd69b6653cd68b06fba5141ed3d7c",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-admission-counter-fence.txt": "5bb1b8499fe5aa42daa7fe417fb86ae96e5ba0d9fe802a90ff91dc5d273b4d64",
      "docs/plans/live-usage-recovery/evidence/pr-fixup-main-mcp-merge.txt": "9ab25a0ab7e9ca3fa71a4a53c9bb1219c14c4bb04a47837fad349712d84e104b"
    },
    "verdict": "pass",
    "resolution": "Rechecked the merged SSO fixture, Codex native usage and provider replacement. The earlier scenario evidence is retained."
  }
]
```
