---
id: "10-dedup"
specification_version: 1
title: "Coalesce repeated requests and measure recovery"
status: done
wave: 4
depends_on:
  - 08-interrupt
  - 09-revision
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-TASKS-STEP-AUTHORITY-010
acceptance_criteria:
  - AC-TASKS-STEP-AUTHORITY-010.1
system_design:
  - ../../specs/tasks/system-design/workflow-completion.md
  - ../../specs/tasks/system-design/workflow-completion-continuity.md
---

# Task 10 — Coalesce repeated requests and measure recovery

## Summary

Apply stable event keys, outstanding request versions, tombstones and low-cardinality counters across provider, peer and queue ingress. Compare the same scripted run with replay enabled and disabled.

## In scope

Include message operation replay and steptelemetry counters. Check bounded label sets, no high-cardinality data and a histogram of correction latency with fake time. Test duplicate client operations with conflicting metadata.

Implement the [design](../../specs/tasks/system-design/workflow-completion.md) for REQ-TASKS-STEP-AUTHORITY-010. Exercise SQLite and isolated PostgreSQL with two connections, migration replay and restart. Require KANDEV_TEST_POSTGRES_DSN and report skips as gaps.

## Out of scope

Quota accounting and fuzzy message matching.

## Acceptance

- Coalesce the same request once, retain unresolved work and all distinct instructions, ignore obsolete success and expose privacy-safe counts.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/task_operations.go",
    "apps/backend/internal/orchestrator/workflow_wait.go",
    "apps/backend/internal/orchestrator/messagequeue/service.go",
    "apps/backend/internal/orchestrator/messagequeue/external_queue_receipt_test.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate.go",
    "apps/backend/internal/github/poller.go",
    "apps/backend/internal/orchestrator/workflow_dedup_test.go",
    "apps/backend/internal/steptelemetry/metrics.go",
    "apps/backend/internal/steptelemetry/metrics_vars.go",
    "apps/backend/internal/mcp/server/handlers.go",
    "apps/backend/internal/mcp/server/server.go",
    "apps/backend/internal/mcp/handlers/message_task_operation.go",
    "apps/backend/internal/orchestrator/step_handoff_carry.go",
    "apps/backend/internal/steptelemetry/workflow_dedup_test.go",
    "apps/backend/internal/orchestrator/completion_verification.go",
    "apps/backend/internal/orchestrator/workflow_wait_budget_test.go",
    "apps/backend/internal/agentctl/server/api/workflow_process_test.go",
    "apps/backend/internal/github/workflow_wait.go",
    "apps/backend/internal/github/workflow_wait_test.go",
    "apps/backend/internal/mcp/handlers/workflow_wait.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_sources.go",
    "apps/backend/internal/mcp/handlers/workflow_wait_test.go",
    "apps/backend/internal/mcp/server/workflow_wait.go",
    "apps/backend/internal/mcp/server/workflow_wait_test.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/workflow_interrupt.go",
    "apps/backend/internal/orchestrator/workflow_interrupt_test.go",
    "apps/backend/internal/orchestrator/workflow_process.go",
    "apps/backend/internal/orchestrator/workflow_process_test.go",
    "apps/backend/internal/orchestrator/workflow_wait_test.go",
    "apps/backend/internal/steptelemetry/workflow_metrics.go",
    "apps/backend/internal/task/handlers/workflow_process_test.go",
    "apps/backend/internal/task/models/workflow_process.go",
    "apps/backend/internal/task/models/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/message.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/review_candidate_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_dispatch.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_evaluation.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_postgres_test.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_sources.go",
    "apps/backend/internal/task/repository/sqlite/workflow_wait_test.go"
  ],
  "scenarios": [
    {
      "id": "dedup-1",
      "ac": [
        "AC-TASKS-STEP-AUTHORITY-010.1"
      ],
      "owner": "10-dedup",
      "setup": "Outstanding correction on A followed by revision B",
      "action": "Repeat at 07:23 after restart alongside distinct findings, revised proof, human instructions and late green A",
      "expected": "Coalesce the same request once, retain unresolved work and all distinct instructions, ignore obsolete success and expose privacy-safe counts",
      "check": "Go race test TestWorkflowDedup/dedup-1. Inspect independent readback and side-effect counts with the Verification command. Replay a plain legacy correction through peer response and explicit fresh owner decision. Prove an undelivered reply blocks. Race duplicate CI and peer notifications against the same wait and check the queue receipt and wake counts.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    }
  ]
}
```

## Verification

Use TestWorkflowDedup with the scenario IDs as subtests in each listed package for its boundary. Verify every package reports the named test and applicable subcases. Zero matches or skips are evidence gaps.

Start with the failing case in `apps/backend/internal/orchestrator/workflow_dedup_test.go`. Text similarity could suppress real findings. Send identical human text with separate IDs and a reused request with changed evidence. Inspect replay cost and exported labels. Retain the failing and passing output, observed effects and exact input hashes under the [evidence rules](plan.md#evidence-and-resume). This order verifies a nonvisual service boundary.

```bash
set -e
test -n "$KANDEV_TEST_POSTGRES_DSN"
(cd apps/backend && go test -trimpath -tags fts5 -p 1 -race -count=1 -v ./internal/orchestrator ./internal/steptelemetry -run '^TestWorkflowDedup$')
```

## Files likely touched

- `apps/backend/internal/orchestrator/task_operations.go`
- `apps/backend/internal/orchestrator/workflow_wait.go`
- `apps/backend/internal/orchestrator/messagequeue/service.go`
- `apps/backend/internal/orchestrator/messagequeue/external_queue_receipt_test.go`
- `apps/backend/internal/task/repository/sqlite/review_candidate.go`
- `apps/backend/internal/github/poller.go`
- `apps/backend/internal/orchestrator/workflow_dedup_test.go`

- `apps/backend/internal/steptelemetry/metrics.go`
- `apps/backend/internal/steptelemetry/metrics_vars.go`
- `apps/backend/internal/mcp/server/handlers.go`
- `apps/backend/internal/mcp/server/server.go`
- `apps/backend/internal/mcp/handlers/message_task_operation.go`
- `apps/backend/internal/orchestrator/step_handoff_carry.go`
- `apps/backend/internal/steptelemetry/workflow_dedup_test.go`

Additional source, fixture and verification inputs

- `apps/backend/internal/orchestrator/completion_verification.go`
- `apps/backend/internal/orchestrator/workflow_wait_budget_test.go`

## Dependencies

08-interrupt, 09-revision

## Risks

Text similarity could suppress real findings. Send identical human text with separate IDs and a reused request with changed evidence. Inspect replay cost and exported labels.

## Parallelism

sequential

## Inputs

[Requirements](../../specs/tasks/requirements/workflow-completion.md), linked design, [plan](plan.md) and the scenario input list. Reconcile actual touched paths before verification.

## Results
Pending.

```json
[
  {
    "id": "dedup-1",
    "attempt": 1,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; digest binds declared order inputs",
    "digest": "993d3fba00139e88dab879f12e14cb88824ca639bb6eec6aa23b2f9664813b2c",
    "command": "PostgreSQL-enabled orchestrator and steptelemetry TestWorkflowDedup race selector from Verification",
    "observed": "TestWorkflowDedup/dedup-1 passed under race in orchestrator and steptelemetry, covering duplicate provider/peer coalescing, retained findings and distinct instructions across revision, isolated PostgreSQL two-connection receipt replay/restart, bounded counters and fixed correction-latency buckets.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/order10-dedup-final.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/order10-dedup-final.log": "8805676b450d0e7dc6978b6398ab0dc89a2479b10dd34f80278362ce99cca372"
    },
    "verdict": "pass"
  },
  {
    "id": "dedup-1",
    "attempt": 2,
    "revision": "094fe7eb06a286b64d2766059f86cd2fa2dbb707 + dirty worktree; lint-only refactor inputs",
    "digest": "212fb63e6a7324ad7e7a5e7bd372e6c89fe6239fe10dad6764cdb971c584c650",
    "command": "PostgreSQL-enabled orchestrator and steptelemetry TestWorkflowDedup race selector from Verification",
    "observed": "After the lint-only refactor of shared workflow code, the PostgreSQL-enabled orchestrator and steptelemetry TestWorkflowDedup race selector passed against the current declared inputs.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order10-dedup.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/lintfix-order10-dedup.log": "66ea52e9e0b00233b5cb40052f8c22e3cd678a078d2322c92b8267eb9d31749a"
    },
    "verdict": "pass",
    "resolution": "Refreshed proof after lint-only refactors to shared workflow code and declaration of split source inputs; reran the exact affected selector against the current digest."
  },
  {
    "id": "dedup-1",
    "attempt": 3,
    "revision": "302488ec8452fd69552f4a8371ce4420ef1eb28e + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "effe8c5cf82ef89a860c3491c88d079b77cacedb3573506fb1ce15b9eb4a57c7",
    "command": "PostgreSQL-enabled TestWorkflowDedup race selector from Verification",
    "observed": "The PostgreSQL-enabled orchestrator/steptelemetry TestWorkflowDedup race selector passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order10-dedup.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log"
    ],
    "verdict": "pass",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222/order10-dedup.log": "335e114d9c0d666bfbcbd1fbd1e25b529d018095d4cf78cc3fc22ff3721b9e57"
    },
    "resolution": "Corrected the PR #6088 review findings and refreshed affected proof and declarations against the current digest."
  },
  {
    "id": "dedup-1",
    "attempt": 4,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "01eed663d1ff63e25726b432cad1edd3a22a4918c4e7d1c5bf019f6e171b826a",
    "command": "PostgreSQL-enabled TestWorkflowDedup race selector and changed-package lint from Verification",
    "observed": "TestWorkflowDedup passed under race including duplicate event dispatch, PostgreSQL restart/replay and bounded metric labels; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order10-dedup.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 review findings and refreshed the affected selector, captures and declarations against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order10-dedup.log": "58ad37385e42d87fe1a1d7b1a07286ee4a02946f1e3fd87d2356a80c9056a03d"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 5,
    "revision": "95da7284f085939c0bef952fe1e8cdd8b8ecfe26 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "a93f8c25b018b38763887144c6e7ba44b78b7c7fbfff737af2e4d8a5a8888f07",
    "command": "PostgreSQL-enabled TestWorkflowDedup race selector and changed-package lint from Verification",
    "observed": "After helper refactors, TestWorkflowDedup passed under race with PostgreSQL restart/replay and bounded metric labels; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order10-dedup.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refactored the flagged complex helper functions without behavior changes and reran the affected verification selectors and lint against the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261222-r2/order10-dedup.log": "d3532949fd834f8c5b368847916f9afcd0a0cc544dbbc5efca0ea71f20cdaf4b"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 6,
    "revision": "6719951ac2e4a916f2eb515fc600fad593cc9bb7 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "76e66026e3dfb16ea8e10f1baa4e8f8ab8eb87e809df932c278470f90cc807a8",
    "command": "Orchestrator and steptelemetry TestWorkflowDedup race selector from Verification with isolated PostgreSQL",
    "observed": "TestWorkflowDedup passed under race including provider/peer duplicate dispatch, revision-surviving findings, PostgreSQL two-connection replay and bounded telemetry labels; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order08-10.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the three PR #6088 regressions and refreshed the affected selector, capture and declaration evidence for the current digest.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r3/order08-10.log": "a0b2b2b7f4368a1bb0a133dd841218e1698887e7b5f9b70b304465ecbc48d938"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 7,
    "revision": "408e0fd97fe9cfd63e7d18af7832c6b5d40c3468 + PR #6088 review correction worktree; digest binds declared order inputs",
    "digest": "9580ed854c0abf2e305c35933ff4e331de7d6cfcd5089a15069d3101a977f539",
    "command": "Orchestrator and steptelemetry TestWorkflowDedup race selector from Verification with isolated PostgreSQL",
    "observed": "TestWorkflowDedup passed under race including provider/peer duplicate dispatch, revision-surviving findings, PostgreSQL two-connection replay and bounded telemetry labels with the current wait schema/model inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order08-10.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 first-PUT navigation guard and startup/lease terminal recovery follow-ups and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r4/order08-10.log": "b4716fb7f4df07822dd3a1ee299f1c74cf216261d562c16c768141cd7dbc91df"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 8,
    "revision": "4faa8a3f431d80a0b2662a812baa31a8ceb172a7 + PR #6088 round-5 review correction worktree; digest binds declared order inputs",
    "digest": "34d3ce931d547ae48369ca2835371fc820e8d626c01b36fb1b2f57c0d615ad41",
    "command": "Orchestrator and steptelemetry TestWorkflowDedup race selector from Verification with isolated PostgreSQL",
    "observed": "TestWorkflowDedup passed under race including provider/peer duplicate dispatch, revision-surviving findings, PostgreSQL two-connection replay and bounded telemetry labels with the current wait schema/model inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order10-dedup.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Corrected the PR #6088 terminal-slot and repeated-restart capacity review findings and refreshed affected backend evidence while reusing unchanged UI proof.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r5/order10-dedup.log": "a0f82ed08d41e5674c319259b6788c2803a8892d5836338236ff045a4c8078b2"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 9,
    "revision": "4a2cda1bc44c + PR #6088 round-6 review correction worktree; digest binds declared order inputs",
    "digest": "1faa25c047c4314f798aed6c891b09ca1ed2faca7fecddc870d568ab19f5cea2",
    "command": "Orchestrator and steptelemetry TestWorkflowDedup race selector from Verification with isolated PostgreSQL",
    "observed": "TestWorkflowDedup passed under race including provider/peer duplicate dispatch, revision-surviving findings, PostgreSQL two-connection replay and bounded telemetry labels with the current shared process/wait handler inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/order10-dedup.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Coalesced stale and duplicate verification/process observations before terminal budget spend, retained authoritative revalidation and bounded capacity, settled pending retries consistently, and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r6/order10-dedup.log": "e5f7884600bb15979f0ec6e73056ca390198a6c6b1505cc4f355ad5d82f04aa0"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 10,
    "revision": "65ef15d2a564 + PR #6088 round-7 review correction worktree; digest binds declared order inputs",
    "digest": "147a80eb84edc7bb7e9b158a371e223ddebe9b231208f45a0b25144c8cc0a658",
    "command": "Orchestrator and steptelemetry TestWorkflowDedup race selector from Verification with isolated PostgreSQL",
    "observed": "TestWorkflowDedup passed under race including provider/peer duplicate dispatch, revision-surviving findings, PostgreSQL two-connection replay and bounded telemetry labels with the current shared process/wait handler and hint coalescing inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order10-dedup.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Bounded and durably coalesced hint prechecks before I/O, including transient errors and restart replay, preserved pending authoritative refresh and actual terminal delivery, and refreshed affected evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r7/order10-dedup.log": "3ce30c4cf2fa630e4bec6b4830b26816658807dc153ecfc2ac49ff2ea6537ace"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 11,
    "revision": "622f625a8d7f + PR #6088 merge and review fixup worktree; digest binds declared order inputs",
    "digest": "0edf28d368877b21bcfea1bf333ce0e623dc13fb534827b80ee30a519484f897",
    "command": "Orchestrator and steptelemetry TestWorkflowDedup race selector from Verification with isolated PostgreSQL",
    "observed": "TestWorkflowDedup passed under race including provider/peer duplicate dispatch, revision-surviving findings, PostgreSQL two-connection replay and bounded telemetry labels with the merged base, current shared process/wait handler and hint coalescing inputs; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order10-dedup.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Resolved the base merge conflict, preserved pending terminal-refresh and stable hint fixes, and corrected the seven PR #6088 review findings with refreshed evidence.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order10-dedup.log": "21ec9e911f34f74644c27fd444df94908c27bdf0887a1049748a084eb3ceb44d"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 12,
    "revision": "005a473f0636 + PR #6088 review fixup after merging origin/main 3c582b48; digest binds declared order inputs",
    "digest": "112be256555a2c7b766f2075c32cc82d6494f46e95e878fe77214b23e1f7e8f0",
    "command": "Orchestrator and steptelemetry TestWorkflowDedup race selector from Verification with isolated PostgreSQL",
    "observed": "TestWorkflowDedup passed under race on the merged base including provider/peer duplicate dispatch, revision-surviving findings, PostgreSQL two-connection replay and bounded telemetry labels; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order10-dedup.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed affected order evidence after merging current origin/main while retaining the PR #6088 review fixes.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-changed.log": "adfe48507b04540ba98b3dad852ff8833f36d41ca5b5c4013142e4f5c0633352",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order10-dedup.log": "a11be350917d5215b6726255500e9e0869440a1f8c4b54202baf31bd276e16a6"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 13,
    "revision": "85f33efb7d65 + PR #6088 interleaved duplicate-tick fix worktree; digest binds declared order inputs",
    "digest": "ddae60df91fb63e850146dacb4e0844fb6adb29c4820be6ee71694ca3416910e",
    "command": "Orchestrator and steptelemetry TestWorkflowDedup race selector from Verification with isolated PostgreSQL",
    "observed": "TestWorkflowDedup passed under race including provider/peer duplicate dispatch, revision-surviving findings, PostgreSQL two-connection replay and bounded telemetry labels with the interleaved duplicate-tick hint claim fix; Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order10-dedup.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log"
    ],
    "verdict": "pass",
    "resolution": "Differentiated duplicate unchanged hints from failed/in-flight observations so duplicate ticks preserve reserved terminal capacity while fresh terminal results still dispatch.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/go-lint-interleave.log": "d400795f616c43023d2dbd1f0e4ca3c972ed1ca6b49f28dbf54d4dcb042644af",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r8/order10-dedup.log": "192ba943f814c0e9bd6d385cc669ff0d5c8ce4f35f4d4b1856a1c83b9ab9ff37"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 14,
    "revision": "6aa008cf68f6 + dirty worktree; R9 focused verification",
    "digest": "5d358e8e1152995ee142f2da37a019e3431a40486df8bd63c6925a5242dc1335",
    "command": "Orchestrator and steptelemetry TestWorkflowDedup race selector with isolated PostgreSQL from Verification",
    "observed": "Provider/peer duplicate dispatch, revision-surviving findings, PostgreSQL two-connection replay and bounded telemetry selectors passed under race; changed-Go lint reported 0 issues.",
    "evidence": [
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log"
    ],
    "verdict": "pass",
    "resolution": "Refreshed deduplication evidence against the current owner and wait inputs.",
    "sha256": {
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/remaining-backend-scenarios-race.log": "f9023d3170dec58877db98578007d8a1db0ce9b52fe163be31bc2b1ae04c12a8",
      "/root/.cache/kdev-control/runs/workflow-completion/correction-20261223-r9/go-lint-changed.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 15,
    "revision": "135bcdae76e7ada616600f7cc9a94ff63d3a1b41",
    "digest": "b79cea9ac5d435a5d73521d71d7dc88fe6d14894bc478c7478e45e1d6fe4479f",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent.",
    "observed": "Duplicate requests, revised evidence and privacy-safe telemetry passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log"
    ],
    "verdict": "pass",
    "resolution": "Rechecked against main 4efb6ccd6a16.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 16,
    "revision": "ea6256e615e7427c4342c82f1efcd7750bb783bb plus text-only plan evidence",
    "digest": "0103b55ede6b1e6254574b85af8b4fa1ff8dbffb2b676ac04cf5446feb389d8f",
    "command": "Verification Go race selectors, local PostgreSQL and changed-Go lint. Reused unaffected packages from the rebased parent. Current scoped Go verification on the rebased tree.",
    "observed": "Duplicate requests, revised evidence and privacy-safe telemetry passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main 1b4e00dfac3a. Reused matching proof for unchanged contracts, and checked the affected paths on the rebased tree.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 17,
    "revision": "e91053be7f51 + starter and editor changes",
    "digest": "516311fcb9a444c33afdae6e6c1371ff24808117bf8c9740cf2da5b915b69790",
    "command": "Reused e91053be7f51 evidence for unchanged behavior.",
    "observed": "Duplicate requests, revised evidence and privacy-safe telemetry passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log"
    ],
    "verdict": "pass",
    "resolution": "Retained prior proof for unchanged contracts. Scope of this follow-up is the editor and four built-in templates.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5"
    }
  },
  {
    "id": "dedup-1",
    "attempt": 18,
    "revision": "3b04b4b9843a716261c0c3e08e03c5efb4eeb5cc plus text-only plan evidence",
    "digest": "1435c8a31575ee9cdc92af86c59d5ffd0b8b3d3e09a6e2f3729e72703bacf4e0",
    "command": "Focused workflow engine and provider checks on the rebased tree. See the attached logs.",
    "observed": "Duplicate requests, revised evidence and privacy-safe telemetry passed.",
    "evidence": [
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log"
    ],
    "verdict": "pass",
    "resolution": "Rebased onto main cabaad17fe37. Reused the prior evidence for unchanged behavior and ran affected backend checks.",
    "sha256": {
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race.log": "98fb9a0cc4b137b805d761a9c05ba47cb65800025ced8797b7b469d936c91eff",
      "/root/.cache/kdev-control/runs/pr6088-rebase/grouped-race-remaining.log": "b667a4940cacb414088624b19394757fe22d29878ef8bd910d23d602d9feff26",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-race.log": "b860546bc2e880ec396ed74eb562aaa9210f613e080a020d16e7bf7f4c86947a",
      "/root/.cache/kdev-control/runs/pr6088-rebase/pty-lint.log": "e92606b0bf483111dff0a120c315ea165821348f31365020e2468a0059095c47",
      "/root/.cache/kdev-control/runs/pr6088-fixup3/backend-race.log": "86246e44691cfcfe4f9b7387b29da941e470d37dc466535ad955799691fd5aa5",
      "/root/.cache/kdev-control/runs/pr6088-final-rebase/engine.log": "dfeb9cb5c3e24fd56f6a96832b7bcdc102e555fc25ab8cfd1875e74e0b322038"
    }
  }
]
```
