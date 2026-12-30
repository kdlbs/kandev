---
id: "01-retire-preceding-error"
specification_version: 1
title: "Retire the error and record the handoff"
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-DYNAMIC-PROFILE-RECOVERY-001
acceptance_criteria:
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.6
  - AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.7
system_design:
  - ../../specs/agents/system-design/dynamic-profile-route-recovery.md
---

# Task 01: Retire the error and record the handoff

## Summary

Retire the stored session error when an automatic dynamic relaunch succeeds, and
record on its message which agent failed, why, and which one continued.

## In scope

- The success branch of `relaunchDynamicTaskAfterFailureOutcomeWithBinding` for the two automatic recovery reasons.
- `execution_profile_id` and `failure_code` on recovery messages of dynamic sessions.
- The `automatic_handoff` record on that message after the launch.
- `TestDynamicHandoff_RetiresPrecedingError` and `TestDynamicHandoff_RecordsHandoffOnMessage`.

## Out of scope

- Manual route actions, pre-result fallback, Office sessions and existing stale errors.
- Changes to `recoverableFailureAfterRoute`.
- Rendering (Task 02).

## Acceptance

- A successful direct or replayed launch sets `dismissed_at` on the preceding error and keeps its record.
- A declined, deferred or failed launch, or a newer failure, leaves an active error and adds no record.
- Each handoff's message keeps its own outcome, code and names. A failed message update does not fail the launch.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/orchestrator/dynamic_launch.go",
    "apps/backend/internal/orchestrator/dynamic_handoff_record.go",
    "apps/backend/internal/orchestrator/dynamic_handoff_record_test.go",
    "apps/backend/internal/orchestrator/event_handlers_agent.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_failover_test.go",
    "apps/backend/internal/orchestrator/dynamic_midturn_replacement_test.go",
    "apps/backend/internal/agent/runtime/dynamic_resolver.go"
  ],
  "scenarios": [
    {
      "id": "retire-after-launch",
      "ac": ["AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.6"],
      "owner": "01-retire-preceding-error",
      "setup": "A stored usage-limit error and an automatic failover or failed-route retry generation",
      "action": "Launch the successor directly or through a ceiling replay",
      "expected": "The stored error has dismissed_at and keeps its message and stamp",
      "check": "TestDynamicHandoff_RetiresPrecedingError: successor launched, deferred launch replayed, failed route retry",
      "surfaces": []
    },
    {
      "id": "keep-active-error",
      "ac": ["AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.6"],
      "owner": "01-retire-preceding-error",
      "setup": "Failover off, a deferred launch, a failing launch, or a new error stored during the launch",
      "action": "Settle the failed turn and run the applicable launch",
      "expected": "The current stored error has no dismissed_at",
      "check": "TestDynamicHandoff_RetiresPrecedingError: no handoff, deferred launch replayed (before replay), successor launch failed, newer failure",
      "surfaces": []
    },
    {
      "id": "record-handoff",
      "ac": ["AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.7"],
      "owner": "01-retire-preceding-error",
      "setup": "A recovery message for the failed attempt, with a different or the same next profile",
      "action": "Launch the successor, then hand off a second time or make the message update fail",
      "expected": "Each message has its own outcome, failure code and profile names; a failed update keeps the launch and the retired error",
      "check": "TestDynamicHandoff_RecordsHandoffOnMessage",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root. Write the tests first. `successor launched`,
`deferred launch replayed`, `failed route retry` and the record tests must fail
before the change.

```bash
(cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'DynamicHandoff|MidTurn|FailedRoute|DynamicRelaunch|LaunchDynamicRouteAction|TurnFailure|Ceiling' -count=1)
gofmt -l apps/backend/internal/orchestrator
git diff --check
```

## Files likely touched

- `apps/backend/internal/orchestrator/dynamic_launch.go`
- `apps/backend/internal/orchestrator/event_handlers_agent.go`
- `apps/backend/internal/orchestrator/dynamic_midturn_replacement_test.go`
- `apps/backend/internal/orchestrator/dynamic_handoff_record.go` and its test
- `apps/backend/internal/agent/runtime/dynamic_resolver.go`

## Dependencies

None.

## Risks

- `dynamic_launch.go` and its relaunch function are already large. Extract a small helper if the Go lint limits require it.

## Parallelism

`sequential`

## Inputs

- AC 001.6, AC 001.7 and the Behavior section of the system design.
- `recordSuccessorLaunches`, `failWithUsageLimit` and `TestMidTurnFailover_DeferredLaunchKeepsContinuationPrompt`.
- The proposed patch in #6467.

## Results

```json
[
  {
    "id": "retire-after-launch",
    "attempt": 1,
    "revision": "3afc001f78bab7f4e160dde7f1819c8738eaccef+dirty",
    "digest": "d6de853416480b9177636e75aabb00b138a91f35caf41282862dfbb29ab39048",
    "command": "cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'DynamicHandoff|MidTurn|FailedRoute|DynamicRelaunch|LaunchDynamicRouteAction|TurnFailure|Ceiling' -count=1 -v",
    "observed": "RED left the error active in all three cases. GREEN set dismissed_at after a direct launch, a ceiling replay and a failed-route retry.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/go-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/go-race.log": "b502b1227580a4aa7e8e5adaf5ede5272db7d3beb39df39cb0a9f32c5e6e28c7"
    },
    "verdict": "pass"
  },
  {
    "id": "keep-active-error",
    "attempt": 1,
    "revision": "3afc001f78bab7f4e160dde7f1819c8738eaccef+dirty",
    "digest": "d6de853416480b9177636e75aabb00b138a91f35caf41282862dfbb29ab39048",
    "command": "cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'DynamicHandoff|MidTurn|FailedRoute|DynamicRelaunch|LaunchDynamicRouteAction|TurnFailure|Ceiling' -count=1 -v",
    "observed": "No handoff, a deferred launch before replay, a failed launch and a newer failure each kept an active error.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/go-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/go-race.log": "b502b1227580a4aa7e8e5adaf5ede5272db7d3beb39df39cb0a9f32c5e6e28c7"
    },
    "verdict": "pass"
  },
  {
    "id": "record-handoff",
    "attempt": 1,
    "revision": "3afc001f78bab7f4e160dde7f1819c8738eaccef+dirty",
    "digest": "d6de853416480b9177636e75aabb00b138a91f35caf41282862dfbb29ab39048",
    "command": "cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'DynamicHandoff|MidTurn|FailedRoute|DynamicRelaunch|LaunchDynamicRouteAction|TurnFailure|Ceiling' -count=1 -v",
    "observed": "RED had no record. GREEN gave each message its own outcome, code and names, and a failed message update kept the launch and the retired error.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/go-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/go-race.log": "b502b1227580a4aa7e8e5adaf5ede5272db7d3beb39df39cb0a9f32c5e6e28c7"
    },
    "verdict": "pass"
  },
  {
    "id": "retire-after-launch",
    "attempt": 2,
    "revision": "3afc001f78bab7f4e160dde7f1819c8738eaccef+dirty",
    "digest": "da515dd3331cef0e4b2b735f116c63c5fe232764618735294854b789a82dca3f",
    "command": "cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'DynamicHandoff|MidTurn|FailedRoute|DynamicRelaunch|LaunchDynamicRouteAction|TurnFailure|Ceiling' -count=1 -v",
    "observed": "RED left the error active in all three cases. GREEN set dismissed_at after a direct launch, a ceiling replay and a failed-route retry.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/go-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/go-race.log": "5b26fd70326332e7267a4fc7357b2044708defa775595a08d48f78b771e0f16c"
    },
    "verdict": "pass",
    "resolution": "Repeated on the current inputs after the change to the failed-attempt bar."
  },
  {
    "id": "keep-active-error",
    "attempt": 2,
    "revision": "3afc001f78bab7f4e160dde7f1819c8738eaccef+dirty",
    "digest": "da515dd3331cef0e4b2b735f116c63c5fe232764618735294854b789a82dca3f",
    "command": "cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'DynamicHandoff|MidTurn|FailedRoute|DynamicRelaunch|LaunchDynamicRouteAction|TurnFailure|Ceiling' -count=1 -v",
    "observed": "No handoff, a deferred launch before replay, a failed launch and a newer failure each kept an active error.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/go-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/go-race.log": "5b26fd70326332e7267a4fc7357b2044708defa775595a08d48f78b771e0f16c"
    },
    "verdict": "pass",
    "resolution": "Repeated on the current inputs after the change to the failed-attempt bar."
  },
  {
    "id": "record-handoff",
    "attempt": 2,
    "revision": "3afc001f78bab7f4e160dde7f1819c8738eaccef+dirty",
    "digest": "da515dd3331cef0e4b2b735f116c63c5fe232764618735294854b789a82dca3f",
    "command": "cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'DynamicHandoff|MidTurn|FailedRoute|DynamicRelaunch|LaunchDynamicRouteAction|TurnFailure|Ceiling' -count=1 -v",
    "observed": "RED had no record. GREEN gave each message its own outcome, code and names, and a failed message update kept the launch and the retired error.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/go-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a2/go-race.log": "5b26fd70326332e7267a4fc7357b2044708defa775595a08d48f78b771e0f16c"
    },
    "verdict": "pass",
    "resolution": "Repeated on the current inputs after the change to the failed-attempt bar."
  },
  {
    "id": "retire-after-launch",
    "attempt": 3,
    "revision": "07c2280f1b15d3a8d97d9cd8508f5835356e0878",
    "digest": "4e774c655c1bb4d0f6b5a0e749d7d48ae658aded12662bab0534a496417bdc58",
    "command": "cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'DynamicHandoff|MidTurn|FailedRoute|DynamicRelaunch|LaunchDynamicRouteAction|TurnFailure|Ceiling' -count=1 -v",
    "observed": "RED left the error active in all three cases. GREEN set dismissed_at after a direct launch, a ceiling replay and a failed-route retry.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/go-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/go-race.log": "bdb74376c1753fb2e38048363b42073399c494dbd1ac0d0d274b7e43ff320227"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging main and splitting two components to meet the lint limits."
  },
  {
    "id": "keep-active-error",
    "attempt": 3,
    "revision": "07c2280f1b15d3a8d97d9cd8508f5835356e0878",
    "digest": "4e774c655c1bb4d0f6b5a0e749d7d48ae658aded12662bab0534a496417bdc58",
    "command": "cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'DynamicHandoff|MidTurn|FailedRoute|DynamicRelaunch|LaunchDynamicRouteAction|TurnFailure|Ceiling' -count=1 -v",
    "observed": "No handoff, a deferred launch before replay, a failed launch and a newer failure each kept an active error.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/go-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/go-race.log": "bdb74376c1753fb2e38048363b42073399c494dbd1ac0d0d274b7e43ff320227"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging main and splitting two components to meet the lint limits."
  },
  {
    "id": "record-handoff",
    "attempt": 3,
    "revision": "07c2280f1b15d3a8d97d9cd8508f5835356e0878",
    "digest": "4e774c655c1bb4d0f6b5a0e749d7d48ae658aded12662bab0534a496417bdc58",
    "command": "cd apps/backend && go test -trimpath -race ./internal/orchestrator -run 'DynamicHandoff|MidTurn|FailedRoute|DynamicRelaunch|LaunchDynamicRouteAction|TurnFailure|Ceiling' -count=1 -v",
    "observed": "RED had no record. GREEN gave each message its own outcome, code and names, and a failed message update kept the launch and the retired error.",
    "evidence": [
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/go-race.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/dynamic-handoff-error-retirement/a3/go-race.log": "bdb74376c1753fb2e38048363b42073399c494dbd1ac0d0d274b7e43ff320227"
    },
    "verdict": "pass",
    "resolution": "Repeated after merging main and splitting two components to meet the lint limits."
  }
]
```
