---
id: "01-refused-agent-turn"
specification_version: 1
title: Settle a refused agent-started turn
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-TASKS-SESSION-TURN-SETTLEMENT-002
acceptance_criteria:
  - AC-TASKS-SESSION-TURN-SETTLEMENT-002.8
system_design:
  - ../../specs/tasks/system-design/session-turn-settlement.md
---

# Settle a refused agent-started turn

## Summary

When a provider refuses the first request of an agent-started turn, ACP v2 reports
`running` and then an idle error with no content. Kandev drops it. Settle that
failure once and show the provider's error.

## In scope

In `settleUnsolicitedNotification`, accept an idle whose stop reason is the error
reason when `unsolicitedRunning` is set, even if `unsolicitedActivity` is not.
Exclude that case from `maintenance_only`. Keep the order of the existing guards.
Update the function comment to state the invariant.

## Out of scope

Account failover (#6162, #6164), error classification, v1, retry policy and copy.

## Acceptance

1. `running` followed by an idle error without output emits one synthetic error with the provider message.
2. A stale idle error before `running`, and a repeated idle error, emit nothing.
3. The failure has no maintenance marker. Non-error idle, compaction, replay and prompt-owned turns behave as before.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_recovery_test.go",
    "apps/backend/internal/agentctl/server/process/manager.go",
    "apps/backend/internal/agentctl/server/process/delivery_event_identity_test.go",
    "apps/backend/internal/agentctl/server/api/processes_test.go",
    "apps/backend/internal/agentctl/server/process/runner.go",
    "apps/backend/internal/agentctl/server/process/runner_piped.go",
    "apps/backend/internal/agentctl/server/process/runner_output_unix_test.go"
  ],
  "scenarios": [
    {
      "id": "refused-first-request",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.8"
      ],
      "owner": "01-refused-agent-turn",
      "setup": "An attached v2 session with no prompt in flight receives a stale idle error.",
      "action": "Send running, an idle error with a provider message, then the same idle error again.",
      "expected": "Only the middle idle emits an event: one synthetic error carrying the provider message, zero prompt generation and no maintenance marker.",
      "check": "TestWireUnsolicitedNotificationErrorWithoutOutputSettlesFailureOnce in notification_recovery_test.go",
      "surfaces": []
    },
    {
      "id": "existing-settlement",
      "ac": [
        "AC-TASKS-SESSION-TURN-SETTLEMENT-002.8"
      ],
      "owner": "01-refused-agent-turn",
      "setup": "Existing fixtures for armed activity, compaction, replay and pending successors.",
      "action": "Run the acpv2 package.",
      "expected": "All existing settlement outcomes are unchanged.",
      "check": "The acpv2 package tests pass with the race detector.",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the first command before the change and record the failure, then run both.

```bash
(cd apps/backend && go test -trimpath -tags fts5 ./internal/agentctl/server/adapter/transport/acpv2 -count=1 -run '^TestWireUnsolicitedNotificationErrorWithoutOutputSettlesFailureOnce$')
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agentctl/server/adapter/transport/acpv2 -count=1)
(cd apps/backend && go test -trimpath -tags fts5 -race ./internal/agentctl/server/process -count=1 -run 'Submission')
gofmt -l apps/backend/internal/agentctl/server/adapter/transport/acpv2
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acpv2/notification_recovery_test.go`
- `apps/backend/internal/agentctl/server/process/manager.go`
- `apps/backend/internal/agentctl/server/process/delivery_event_identity_test.go`
- `apps/backend/internal/agentctl/server/api/processes_test.go` (unrelated wait race that also failed on `main`)
- `apps/backend/internal/agentctl/server/process/runner.go`
- `apps/backend/internal/agentctl/server/process/runner_piped.go`
- `apps/backend/internal/agentctl/server/process/runner_output_unix_test.go`

The runner files fix lost output of fast-exiting commands. That defect is on
`main` and made a required backend check fail. It is not part of the refused-turn
requirement.

## Dependencies

None.

## Risks

A late idle error from a finished cycle could settle a new failure. Clearing the
running state on every settlement and the stale-frame case guard this.

## Parallelism

Independent of the other tasks. Run in order in the shared session.

## Inputs

Use the design section "Refused agent-started turns" and the existing wire
fixtures in `notification_recovery_test.go`.

## Results

```json
[
  {
    "id": "refused-first-request",
    "attempt": 1,
    "revision": "328a38018f with regressions before the fix",
    "digest": "Historical failing run before the fix, input snapshot unavailable",
    "observed": "The wire test timed out waiting for the error event.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/first-failures.txt"
    ],
    "verdict": "fail",
    "resolution": "Settle an idle error after an observed running state.",
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/first-failures.txt": "d7f07b67f7adb5a138e3a4f2e1cbe42c3ef6154fcd2f225fab126da105b7e543"
    }
  },
  {
    "id": "refused-first-request",
    "attempt": 2,
    "revision": "328a38018f with dirty implementation and test inputs",
    "digest": "0cdda913fd61e6538660508268b9147425ebc7656672154b8a12fe3ddd0401ef",
    "observed": "One synthetic error carried the provider message without a maintenance marker. Stale and repeated idle errors emitted nothing.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/acpv2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/acpv2.log": "e28d0042bcecc39cbb94b3dcdadeefca1177e4f6820f27f086855a2a1c15e9e0"
    },
    "verdict": "pass",
    "resolution": "Fixed the cause recorded in the previous attempt and reran the check."
  },
  {
    "id": "existing-settlement",
    "attempt": 1,
    "revision": "328a38018f with dirty implementation and test inputs",
    "digest": "0cdda913fd61e6538660508268b9147425ebc7656672154b8a12fe3ddd0401ef",
    "observed": "The whole acpv2 package passed with the race detector.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/acpv2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/acpv2.log": "e28d0042bcecc39cbb94b3dcdadeefca1177e4f6820f27f086855a2a1c15e9e0"
    },
    "verdict": "pass"
  },
  {
    "id": "refused-first-request",
    "attempt": 3,
    "revision": "aef2dbd4da before the review fix",
    "digest": "Historical failing run before the review fix, input snapshot unavailable",
    "observed": "A refusal that arrived while a prompt was pending took that prompt's submission identity.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/review-failures.txt"
    ],
    "verdict": "fail",
    "resolution": "Excluded agent-started errors from submission attribution, as completions already were.",
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/review-failures.txt": "57250e29974de546e30882c9fffbd56cf2d5fb1938af2848f4581f6ef1c3b296"
    }
  },
  {
    "id": "refused-first-request",
    "attempt": 4,
    "revision": "aef2dbd4da with dirty review-fix inputs",
    "digest": "0cdda913fd61e6538660508268b9147425ebc7656672154b8a12fe3ddd0401ef",
    "observed": "The refusal carried no submission identity, the prompt kept its own, and the wire test still passed.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/acpv2-2.log",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/process-2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/acpv2-2.log": "8e8ee087396db7992376b6dc9ae3313113185cfe1188ee05c5ef434176cc1d75",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/process-2.log": "ae9b501b2597b428d5d9f5ed8f449b2e7a50665aad13134c0c0adab413583393"
    },
    "verdict": "pass",
    "resolution": "Fixed the cause recorded in the previous attempt and reran the check."
  },
  {
    "id": "existing-settlement",
    "attempt": 2,
    "revision": "aef2dbd4da before the review fix",
    "digest": "Historical failing run before the review fix, input snapshot unavailable",
    "observed": "CI failed in the agentctl API package. The runner closed output pipes before its readers finished, so a fast command lost its output.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/fast-exit-output-red.log"
    ],
    "verdict": "fail",
    "resolution": "Own the output pipes, drain them before the terminal status and close them after a bounded wait.",
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/fast-exit-output-red.log": "4574383cf1f31306ab3dbeb56e2c0b78db08a6b0206c066b5228f6e900616ad8"
    }
  },
  {
    "id": "existing-settlement",
    "attempt": 3,
    "revision": "aef2dbd4da with dirty review-fix inputs",
    "digest": "0cdda913fd61e6538660508268b9147425ebc7656672154b8a12fe3ddd0401ef",
    "observed": "The process and API packages passed with the race detector, and the failing tests passed 1,440 runs under CPU contention.",
    "evidence": [
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/runner-output.log",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/acpv2-2.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/runner-output.log": "6b7bc6aab958847acb6290f3c1e81f692908443ed1b47c4c4ffb0bf88862f6ee",
      "~/.cache/kdev-control/runs/acp-recovery-and-watch-links-20261225/acpv2-2.log": "8e8ee087396db7992376b6dc9ae3313113185cfe1188ee05c5ef434176cc1d75"
    },
    "verdict": "pass",
    "resolution": "Fixed the cause recorded in the previous attempt and reran the check."
  }
]
```
