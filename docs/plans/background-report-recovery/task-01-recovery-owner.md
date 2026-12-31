---
id: "01-recovery-owner"
title: "Keep recovery on the current prompt"
specification_version: 1
status: done
wave: 1
depends_on: []
finishes_after: []
plan: "plan.md"
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-012
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-012.11
system_design:
  - ../../specs/agents/system-design/background-work-omp.md
---

# Task 01: Keep recovery on the current prompt

## Summary

Stop background events from replacing the submission that Kandev recovers after a
connection loss.

## In scope

- `prepareAgentEventWithReceipt` and `preparedLegacyAgentEvent` share one condition
  that excludes `background_work_updated` and `background_work_output`.

## Out of scope

- The submission ID on the event itself. It stays the origin of the report.

## Acceptance

- With durable delivery, a connection loss after a background report of prompt A during
  prompt B attaches B again, and B settles once.
- Without durable delivery, the disconnect names prompt B.
- The report is received as before.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/streams_events.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams_events_background_work_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_reconciliation.go",
    "apps/backend/internal/agent/runtime/lifecycle/streams.go",
    "apps/backend/internal/agent/runtime/lifecycle/delivery_reconciliation_test.go",
    "apps/backend/internal/agent/runtime/lifecycle/durable_retention_bootstrap_test.go"
  ],
  "scenarios": [
    {
      "id": "durable-recovery-owner",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-012.11"],
      "owner": "01-recovery-owner",
      "setup": "durable delivery with prompt A settled and prompt B running",
      "action": "deliver a live background report and an output chunk of prompt A, recover, then let prompt B end and recover again",
      "expected": "both reports are received for prompt A, the first recovery attaches prompt B, and only prompt B settles",
      "check": "go test -race on the lifecycle package",
      "surfaces": []
    },
    {
      "id": "legacy-disconnect-owner",
      "ac": ["AC-AGENTS-BACKGROUND-WORK-012.11"],
      "owner": "01-recovery-owner",
      "setup": "a connection without durable delivery with prompt B running",
      "action": "deliver both background event types of prompt A, then lose the connection",
      "expected": "the disconnect reports an uncertain outcome for prompt B",
      "check": "go test -race on the lifecycle package",
      "surfaces": []
    }
  ]
}
```

## Verification

Run from the repository root.

```bash
(cd apps/backend && go test -trimpath -race -count=1 ./internal/agent/runtime/lifecycle -run 'TestBackgroundReport|Submission|DeliveryReconcil|SettledToolUpdate|CodexMCPStartup')
```

## Files likely touched

- `apps/backend/internal/agent/runtime/lifecycle/streams_events.go`
- `apps/backend/internal/agent/runtime/lifecycle/streams_events_background_work_test.go`

## Dependencies

None.

## Risks

- An event that arrives first after a backend restart must not leave the execution
  without a submission. Adoption already sets it from the active peer submission.

## Parallelism

`parallel-safe`

## Inputs

- [Delivery](../../specs/agents/system-design/background-work-omp.md#delivery)

## Results

Before the change, the durable test failed because recovery returned `terminal_settled`
instead of `running_attached`, and the other test failed because the disconnect named
prompt A. After the change, the command above passes with 47 tests.

In the full lifecycle package without the race detector, only retained-workspace probe
tests fail on this machine. The five that the first focused selection ran fail in the
same way with the original source file.

After adding the recovery implementation and shared fixtures to the scenario inputs,
the focused race command passes for both scenarios. The new attempts use the updated
input digest and keep the original attempts for history.

```json
[
  {
    "id": "durable-recovery-owner",
    "attempt": 1,
    "revision": "7bf0bb7c590f66ddac566aea0e7ef2b4212a0ef2 with this change uncommitted",
    "digest": "cc70584d31e38c9bc3f8da0835855fa7418d497ff0783993f3cc27b329f176bb",
    "observed": "Both reports were received for prompt A, the first recovery returned running_attached for prompt B, and only prompt B settled.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/order07/focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/order07/focused.log": "8fc5375ab412cca608340e42f8c30f7c1e77c7a8f0df4057176cd8930588c61e"
    }
  },
  {
    "id": "legacy-disconnect-owner",
    "attempt": 1,
    "revision": "7bf0bb7c590f66ddac566aea0e7ef2b4212a0ef2 with this change uncommitted",
    "digest": "cc70584d31e38c9bc3f8da0835855fa7418d497ff0783993f3cc27b329f176bb",
    "observed": "The disconnect signalled an uncertain outcome that names prompt B.",
    "verdict": "pass",
    "evidence": [
      "~/.cache/kdev-control/runs/omp-background-work/order07/focused.log"
    ],
    "sha256": {
      "~/.cache/kdev-control/runs/omp-background-work/order07/focused.log": "8fc5375ab412cca608340e42f8c30f7c1e77c7a8f0df4057176cd8930588c61e"
    }
  },
  {
    "id": "durable-recovery-owner",
    "attempt": 2,
    "revision": "e48cd33c21bd63438751731d7c78fa09697882e4 with scenario input correction",
    "digest": "9cc4ff29efbbcfeed5f821a7ba9691a4ee9abbd83da0f6e7c3c96e0280d21e35",
    "resolution": "Re-ran with the recovery implementation and shared fixtures included in the input digest.",
    "observed": "Both reports were received for prompt A, recovery attached prompt B, and only prompt B settled.",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/pr-6541-inputs.CCm2Ac/focused.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/pr-6541-inputs.CCm2Ac/focused.log": "8e6e8583658112eb1904b4efb2c3f5c6f71ac065877b4764612c887c46fdc4d2"
    }
  },
  {
    "id": "legacy-disconnect-owner",
    "attempt": 2,
    "revision": "e48cd33c21bd63438751731d7c78fa09697882e4 with scenario input correction",
    "digest": "9cc4ff29efbbcfeed5f821a7ba9691a4ee9abbd83da0f6e7c3c96e0280d21e35",
    "resolution": "Re-ran with the recovery implementation and shared fixtures included in the input digest.",
    "observed": "The disconnect reported an uncertain outcome for prompt B.",
    "verdict": "pass",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/pr-6541-inputs.CCm2Ac/focused.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/pr-6541-inputs.CCm2Ac/focused.log": "8e6e8583658112eb1904b4efb2c3f5c6f71ac065877b4764612c887c46fdc4d2"
    }
  }
]
```
