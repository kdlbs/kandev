---
id: "02-startup-selection"
specification_version: 1
title: "Select actionable startup settlements"
status: done
wave: 2
depends_on: [01-recovery-events]
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-PLATFORM-DELIVERY-RETENTION-003
acceptance_criteria:
  - AC-PLATFORM-DELIVERY-RETENTION-003.1
  - AC-PLATFORM-DELIVERY-RETENTION-003.2
  - AC-PLATFORM-DELIVERY-RETENTION-003.3
  - AC-PLATFORM-DELIVERY-RETENTION-003.4
system_design:
  - ../../specs/platform/system-design/delivery-settlement-replay.md
---

# Task 02: Select actionable startup settlements

## Summary

The global pending list replays every terminal waiting for workflow proof.
Restrict startup to work that can still progress.

## In scope

Add the startup read to the settlement repository boundary. Collect claim
identities once for filtering. Reuse existing guarded mutation and ACK paths.
Exercise live and archived blocks, matching and stale receipts, deferred
signals, pending moves, cancellation with and without proof and late evidence.

## Out of scope

Changing scoped reconciliation, automatic transitions, cleanup or readiness gates.

## Acceptance

- Preserve actionable crash repairs and independent completed-session convergence.
- No per-idle-terminal queries, writes, task reloads or notifications.
- Exact late proof enables normal completion and existing retention eligibility.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    ".changelog/pr-6320.json",
    "apps/backend/internal/orchestrator/agent_delivery_terminal_projection_test.go",
    "docs/specs/platform/system-design/backend-agent-delivery-retention.md",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_retention_prompt_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_archived_settlement.go",
    "apps/backend/internal/orchestrator/event_handlers_test.go",
    "apps/backend/internal/orchestrator/deferred_launch_consume_ceiling_test.go",
    "apps/backend/internal/task/models/agent_delivery.go",
    "apps/backend/internal/orchestrator/agent_delivery_session_state_test.go",
    "apps/backend/internal/orchestrator/queue_send_now_recovery_test.go",
    "apps/backend/internal/orchestrator/agent_delivery_startup_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_startup.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_startup_test.go",
    "apps/backend/internal/orchestrator/service.go",
    "apps/backend/internal/orchestrator/agent_delivery_settlement.go",
    "apps/backend/internal/orchestrator/agent_delivery_settlement_test.go",
    "apps/backend/internal/orchestrator/agent_delivery_recovery_state.go",
    "apps/backend/internal/orchestrator/agent_delivery_recovery_state_test.go",
    "apps/backend/internal/orchestrator/peer_message_initial_launch_test.go",
    "apps/backend/internal/orchestrator/repo_double_test.go",
    "apps/backend/internal/orchestrator/agent_delivery_session_state.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_dispatch_recovery.go",
    "apps/backend/internal/orchestrator/messagequeue/repository_send_now_recovery.go",
    "apps/backend/internal/task/repository/interface.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_settlement.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_settlement_test.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_session_state.go",
    "apps/backend/internal/task/repository/sqlite/agent_delivery_recovery_state.go"
  ],
  "scenarios": [
    {
      "id": "crash-repair",
      "ac": [
        "AC-PLATFORM-DELIVERY-RETENTION-003.1",
        "AC-PLATFORM-DELIVERY-RETENTION-003.2",
        "AC-PLATFORM-DELIVERY-RETENTION-003.3"
      ],
      "owner": "02-startup-selection",
      "setup": "Persist pending and block_resolved terminals interrupted before each ACK, notice clear, session repair and final commit",
      "action": "Reopen, replace one owner between list and write, fail a claim read and retry",
      "expected": "Exact claims clear once, stale owner cannot change successor, failure propagates, no resend or invented outcome",
      "check": "TestDeliveryStartupCandidates and TestDeliveryStartupReplay/crash inspect claims, blocks, notices and submission timestamps",
      "surfaces": [],
      "cadence": "early",
      "risk": "high"
    },
    {
      "id": "restart-history",
      "ac": [
        "AC-PLATFORM-DELIVERY-RETENTION-003.1",
        "AC-PLATFORM-DELIVERY-RETENTION-003.3",
        "AC-PLATFORM-DELIVERY-RETENTION-003.4"
      ],
      "owner": "02-startup-selection",
      "setup": "Seed 13248 idle terminals plus actionable controls sorted last, including a superseded terminal",
      "action": "Run fresh startup twice on the same store, commit one exact deferred receipt and restart again",
      "expected": "Zero idle settlement calls or publications, all controls repaired, only the newly eligible terminal completes on the last restart",
      "check": "TestDeliveryStartupReplay/history counts calls and events, reads persisted effects, logs duration and query counts",
      "surfaces": [],
      "cadence": "integrated",
      "risk": "standard"
    }
  ]
}
```

## Verification

Run the crash matrix first. The most dangerous failure is losing an ACK after
block resolution. Reopen persisted fixtures with a fresh service and assert
both claim stores, exact outcome, session state, retained evidence and zero
duplicate sends. Include stale generation and a mismatched receipt. Verify
a scoped retry still works. No separate UI entry path changes.

Before filtering, run the history case against the existing startup entry
and retain the failing counts. Use identical SQLite fixtures, host and build
flags after the change. Compare zero and 13,248 idle rows at fixed actionable
count, recording statement counts, attempts, events and elapsed queue time
excluding seeding. Use counts for acceptance. Inspect query plans for repeated
history scans. Exercise repository cases with a disposable PostgreSQL DSN
via KANDEV_TEST_POSTGRES_DSN and record any unavailable coverage explicitly.

```bash
(cd apps/backend && go test -trimpath -tags fts5 -count=1 -v ./internal/task/repository/sqlite ./internal/orchestrator -run '^(TestTerminalSettlementPublishesWithoutRuntimeRecoveryRecord|TestDeliveryStartupCandidates|TestDeliveryStartupReplay|TestDeliverySettlementCrashBoundaries|TestDeliverySettlementRepairsAfterQueueClaimCleanup|TestDeliverySettlementRetriesWhenQueueClaimChangesDuringAcknowledgement|TestDeliveryTerminalSettlesMatchingSendNowClaim|TestDeliveryRetentionWorkflowOutcome|TestDeliverySessionState.*|TestDeliveryRetentionPrompt|TestDeliveryRetentionPartialTerminal|TestDeliveryTerminalSettlementResolvesArchivedBlock|TestRepoDoubleIsTheOnlyRepositoryEmbedding)$')
(cd apps/backend && go run ./cmd/sqlguard ./internal && go test -trimpath -race ./internal/persistence/storeconformance -count=1)
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/service.go`
- `apps/backend/internal/orchestrator/agent_delivery_settlement.go`
- `apps/backend/internal/orchestrator/agent_delivery_settlement_test.go`
- `apps/backend/internal/orchestrator/agent_delivery_recovery_state.go`
- `apps/backend/internal/orchestrator/agent_delivery_session_state.go`
- `apps/backend/internal/orchestrator/messagequeue/repository_dispatch_recovery.go`
- `apps/backend/internal/orchestrator/messagequeue/repository_send_now_recovery.go`
- `apps/backend/internal/task/repository/interface.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_settlement.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_settlement_test.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_session_state.go`
- `apps/backend/internal/task/repository/sqlite/agent_delivery_recovery_state.go`

## Dependencies

01-recovery-events

## Risks

A receipt-only filter misses unfinished cleanup. An unbounded per-session fallback can reintroduce replay for active successors.

## Parallelism

sequential

## Inputs

[Settlement design](../../specs/platform/system-design/delivery-settlement-replay.md)
and [crash recovery criteria](../../specs/platform/requirements/backend-agent-delivery-retention.md).
Use the existing delivery fixtures. All checks are nonvisual.

## Results

```json
[
  {
    "id": "crash-repair",
    "attempt": 1,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd + working tree",
    "digest": "4d87239aff3e255e041ce7212e5e430b20497ee33bde5d9a2dda061aaf07cb88",
    "observed": "Queue and Send Now claims survived failed reads and cleared on reopen without resend. Active session repair succeeded without inventing a receipt. A replacement generation prevented stale repair. SQLite and PostgreSQL covered live and archived blocks, stale receipts and supersession. SQL guard, store conformance with race detection and the backend build passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/6318/final2",
      "/home/worker/.cache/kdev-control/runs/6318/persist",
      "/home/worker/.cache/kdev-control/runs/6318/build"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/6318/final2": "e6ed16a2654f860ce31107cbd4273daf7f7861076072c5376da45c3200f4717e",
      "/home/worker/.cache/kdev-control/runs/6318/persist": "c1bb4df9dd7c89d80af592a2c278e9afb5ba84e8e81fc0d771b01f727b45944e",
      "/home/worker/.cache/kdev-control/runs/6318/build": "315f43cacba0c7a54fcf9f9770b89b7497b751990818cfe03f9f1756389da9a7"
    },
    "verdict": "pass"
  },
  {
    "id": "restart-history",
    "attempt": 1,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd + working tree",
    "digest": "4d87239aff3e255e041ce7212e5e430b20497ee33bde5d9a2dda061aaf07cb88",
    "observed": "Before filtering, the fixture rewrote all 13248 idle effects in 6415 ms. The filtered first run took 64 ms with zero history writes and one control session read. The second restart had zero session reads or updates. A late receipt completed the control on restart three. SQLite tracing showed 25, 3 and 28 statements at both history sizes and an indexed supersession lookup.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/6318/red-history",
      "/home/worker/.cache/kdev-control/runs/6318/final2",
      "/home/worker/.cache/kdev-control/runs/6318/trace"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/6318/red-history": "b84d4707e5e57b9c9cf074f680277a676e5ae695305b0580fdd3e6a4e4b63ec7",
      "/home/worker/.cache/kdev-control/runs/6318/final2": "e6ed16a2654f860ce31107cbd4273daf7f7861076072c5376da45c3200f4717e",
      "/home/worker/.cache/kdev-control/runs/6318/trace": "a078071670745e49d9b578994ca0e62aee4256c5452e7993158c597d9c22d4c7"
    },
    "verdict": "pass"
  },
  {
    "id": "crash-repair",
    "attempt": 2,
    "resolution": "Included the parent retention design in the evidence inputs and repeated all focused cases with unchanged production and test files.",
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd + working tree",
    "digest": "fcb08cc2f43b7ff07da4e815f235ce92037fea72881f5faba207590096811bb1",
    "observed": "Repeated the focused suite after declaring the parent retention design as an input. All cases passed. Queue and Send Now claims survived failed reads and cleared on reopen without resend. Active session repair succeeded without inventing a receipt. A replacement generation prevented stale repair. SQLite and PostgreSQL covered live and archived blocks, stale receipts and supersession. SQL guard, store conformance with race detection and the backend build passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/6318/final2",
      "/home/worker/.cache/kdev-control/runs/6318/persist",
      "/home/worker/.cache/kdev-control/runs/6318/build",
      "/home/worker/.cache/kdev-control/runs/6318/recheck"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/6318/final2": "e6ed16a2654f860ce31107cbd4273daf7f7861076072c5376da45c3200f4717e",
      "/home/worker/.cache/kdev-control/runs/6318/persist": "c1bb4df9dd7c89d80af592a2c278e9afb5ba84e8e81fc0d771b01f727b45944e",
      "/home/worker/.cache/kdev-control/runs/6318/build": "315f43cacba0c7a54fcf9f9770b89b7497b751990818cfe03f9f1756389da9a7",
      "/home/worker/.cache/kdev-control/runs/6318/recheck": "afb3125c926e2ebd8518d9c5b6cebbe1f79aee4e44fe70dc948255cd991e80b5"
    },
    "verdict": "pass"
  },
  {
    "id": "restart-history",
    "attempt": 2,
    "resolution": "Included the parent retention design in the evidence inputs and repeated all focused cases with unchanged production and test files.",
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd + working tree",
    "digest": "fcb08cc2f43b7ff07da4e815f235ce92037fea72881f5faba207590096811bb1",
    "observed": "Repeated the focused suite after declaring the parent retention design as an input. All cases passed. Before filtering, the fixture rewrote all 13248 idle effects in 6415 ms. The filtered first run took 64 ms with zero history writes and one control session read. The second restart had zero session reads or updates. A late receipt completed the control on restart three. SQLite tracing showed 25, 3 and 28 statements at both history sizes and an indexed supersession lookup.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/6318/red-history",
      "/home/worker/.cache/kdev-control/runs/6318/final2",
      "/home/worker/.cache/kdev-control/runs/6318/trace",
      "/home/worker/.cache/kdev-control/runs/6318/recheck"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/6318/red-history": "b84d4707e5e57b9c9cf074f680277a676e5ae695305b0580fdd3e6a4e4b63ec7",
      "/home/worker/.cache/kdev-control/runs/6318/final2": "e6ed16a2654f860ce31107cbd4273daf7f7861076072c5376da45c3200f4717e",
      "/home/worker/.cache/kdev-control/runs/6318/trace": "a078071670745e49d9b578994ca0e62aee4256c5452e7993158c597d9c22d4c7",
      "/home/worker/.cache/kdev-control/runs/6318/recheck": "afb3125c926e2ebd8518d9c5b6cebbe1f79aee4e44fe70dc948255cd991e80b5"
    },
    "verdict": "pass"
  },
  {
    "id": "crash-repair",
    "attempt": 3,
    "resolution": "Preserve committed block updates separately from notice changes and defer unreadable startup hints to guarded recovery.",
    "revision": "4be9f067212c297d8582c6b046ee121e16c87f0d + working tree",
    "digest": "85d6cdd6e56b83af1a109495b7e6317c598782487093f7c7ff1e0f9be417a194",
    "observed": "The failed metadata decode on both engines now falls back to guarded recovery. Superseded settlement retired, queue and Send Now recovery, generation replacement, archived blocks and retention tests passed. SQL guard, race-enabled persistence checks and backend build passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/6318/fixred",
      "/home/worker/.cache/kdev-control/runs/6318/fix2",
      "/home/worker/.cache/kdev-control/runs/6318/fixpersist",
      "/home/worker/.cache/kdev-control/runs/6318/fixbuild"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/6318/fixred": "f988283975fd225bc5c76088d1237ad631aa5d113691a6ab9fd703c1f174f8de",
      "/home/worker/.cache/kdev-control/runs/6318/fix2": "2f259fddcb942cd32f3591864bd006287c946becf9c656f87767ca823f15084f",
      "/home/worker/.cache/kdev-control/runs/6318/fixpersist": "4ed10b5e27513b4e3abe9c400734e9b77b1a6b28832599225bb77ccf87e96dfa",
      "/home/worker/.cache/kdev-control/runs/6318/fixbuild": "3b28cb84ddadc2df80b49cc1746696045d1a52cf321fe128ca474738e6d32795"
    },
    "verdict": "pass"
  },
  {
    "id": "restart-history",
    "attempt": 3,
    "resolution": "Preserve committed block updates separately from notice changes and defer unreadable startup hints to guarded recovery.",
    "revision": "4be9f067212c297d8582c6b046ee121e16c87f0d + working tree",
    "digest": "85d6cdd6e56b83af1a109495b7e6317c598782487093f7c7ff1e0f9be417a194",
    "observed": "Repeated startup with 13248 idle terminals made no idle writes or publications. The second restart had no session reads. The late receipt completed the control on restart three.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/6318/fix2"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/6318/fix2": "2f259fddcb942cd32f3591864bd006287c946becf9c656f87767ca823f15084f"
    },
    "verdict": "pass"
  },
  {
    "id": "crash-repair",
    "attempt": 4,
    "resolution": "Repeated focused checks after correcting the plan test counts. Preserve committed block updates separately from notice changes and defer unreadable startup hints to guarded recovery.",
    "revision": "4be9f067212c297d8582c6b046ee121e16c87f0d + working tree",
    "digest": "4d89baa49c4502d5e19eeeba2f9bfedc05d2ecde8aa7d36b82cbf9a5c7024edb",
    "observed": "The failed metadata decode on both engines now falls back to guarded recovery. Superseded settlement retired, queue and Send Now recovery, generation replacement, archived blocks and retention tests passed. SQL guard, race-enabled persistence checks and backend build passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/6318/fixred",
      "/home/worker/.cache/kdev-control/runs/6318/renew2",
      "/home/worker/.cache/kdev-control/runs/6318/fixpersist",
      "/home/worker/.cache/kdev-control/runs/6318/fixbuild"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/6318/fixred": "f988283975fd225bc5c76088d1237ad631aa5d113691a6ab9fd703c1f174f8de",
      "/home/worker/.cache/kdev-control/runs/6318/renew2": "7dddd874203a6435be463722f3e0722ba33913c1f88cf90babba71eac3fbe32a",
      "/home/worker/.cache/kdev-control/runs/6318/fixpersist": "4ed10b5e27513b4e3abe9c400734e9b77b1a6b28832599225bb77ccf87e96dfa",
      "/home/worker/.cache/kdev-control/runs/6318/fixbuild": "3b28cb84ddadc2df80b49cc1746696045d1a52cf321fe128ca474738e6d32795"
    },
    "verdict": "pass"
  },
  {
    "id": "restart-history",
    "attempt": 4,
    "resolution": "Repeated focused checks after correcting the plan test counts. Preserve committed block updates separately from notice changes and defer unreadable startup hints to guarded recovery.",
    "revision": "4be9f067212c297d8582c6b046ee121e16c87f0d + working tree",
    "digest": "4d89baa49c4502d5e19eeeba2f9bfedc05d2ecde8aa7d36b82cbf9a5c7024edb",
    "observed": "Repeated startup with 13248 idle terminals made no idle writes or publications. The second restart had no session reads. The late receipt completed the control on restart three.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/6318/renew2"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/6318/renew2": "7dddd874203a6435be463722f3e0722ba33913c1f88cf90babba71eac3fbe32a"
    },
    "verdict": "pass"
  },
  {
    "id": "crash-repair",
    "attempt": 5,
    "resolution": "Verified the published release note alongside the package. Preserve committed block updates separately from notice changes and defer unreadable startup hints to guarded recovery.",
    "revision": "4be9f067212c297d8582c6b046ee121e16c87f0d + working tree",
    "digest": "629f44a310df7797b41ec365b498a2d13f8dd628a47f81b54da027fe8ad3ef11",
    "observed": "The failed metadata decode on both engines now falls back to guarded recovery. Superseded settlement retired, queue and Send Now recovery, generation replacement, archived blocks and retention tests passed. SQL guard, race-enabled persistence checks and backend build passed.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/6318/fixred",
      "/home/worker/.cache/kdev-control/runs/6318/withnote",
      "/home/worker/.cache/kdev-control/runs/6318/fixpersist",
      "/home/worker/.cache/kdev-control/runs/6318/fixbuild"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/6318/fixred": "f988283975fd225bc5c76088d1237ad631aa5d113691a6ab9fd703c1f174f8de",
      "/home/worker/.cache/kdev-control/runs/6318/withnote": "72c2865671738dd052f86a3de981c61b732e6dc476f308f79a683d71e80cf235",
      "/home/worker/.cache/kdev-control/runs/6318/fixpersist": "4ed10b5e27513b4e3abe9c400734e9b77b1a6b28832599225bb77ccf87e96dfa",
      "/home/worker/.cache/kdev-control/runs/6318/fixbuild": "3b28cb84ddadc2df80b49cc1746696045d1a52cf321fe128ca474738e6d32795"
    },
    "verdict": "pass"
  },
  {
    "id": "restart-history",
    "attempt": 5,
    "resolution": "Verified the published release note alongside the package. Preserve committed block updates separately from notice changes and defer unreadable startup hints to guarded recovery.",
    "revision": "4be9f067212c297d8582c6b046ee121e16c87f0d + working tree",
    "digest": "629f44a310df7797b41ec365b498a2d13f8dd628a47f81b54da027fe8ad3ef11",
    "observed": "Repeated startup with 13248 idle terminals made no idle writes or publications. The second restart had no session reads. The late receipt completed the control on restart three.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/6318/withnote"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/6318/withnote": "72c2865671738dd052f86a3de981c61b732e6dc476f308f79a683d71e80cf235"
    },
    "verdict": "pass"
  }
]
```
