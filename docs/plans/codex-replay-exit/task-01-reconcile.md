---
id: "01-reconcile"
specification_version: 1
title: Reconcile retained shells
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-AGENTS-BACKGROUND-WORK-002
acceptance_criteria:
  - AC-AGENTS-BACKGROUND-WORK-002.6
system_design:
  - ../../specs/agents/system-design/acp-v2-preview.md
---

# Task 01: Reconcile retained shells

## Summary

Apply verified Codex exits after successful resume. Keep historical activity silent.

## In scope

Wire replay, internal observation delivery, guarded persistence and regression tests.

## Out of scope

Other providers, UI layout and changes to foreground or queue behavior.

## Acceptance

- A saved running shell leaves active results after a confirmed exit and retains one outcome on reload.
- Duplicate, unmatched, incomplete or stale replay cannot create jobs or overwrite newer work.
- Preserve output, origin and foreground state.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agent/runtime/lifecycle/event_types.go",
    "apps/backend/internal/agent/runtime/lifecycle/events.go",
    "apps/backend/internal/agentctl/types/streams/agent.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/background_work.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acpv2/updates_test.go",
    "apps/backend/internal/agentctl/types/streams/background_work_contract.go",
    "apps/backend/internal/orchestrator/event_handlers_background_work.go",
    "apps/backend/internal/orchestrator/background_work_projection_test.go",
    "apps/backend/internal/task/service/background_work.go",
    "apps/backend/internal/task/service/background_work_test.go"
  ],
  "scenarios": [
    {
      "id": "wire",
      "owner": "01-reconcile",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-002.6"
      ],
      "setup": "Fresh Codex adapter with a saved root",
      "action": "Replay failed call and exit -1 before marker, then complete resume. Repeat with zero and abort before success",
      "expected": "Only successful attaches convey explicit final evidence with correct exit codes and no transcript or foreground events",
      "check": "TestWireCodexReplayExit",
      "surfaces": []
    },
    {
      "id": "delivery",
      "owner": "01-reconcile",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-002.6"
      ],
      "setup": "Serialized exit observation and idle session",
      "action": "Deliver through normal handler twice",
      "expected": "Update-only semantics survive transport and only a committed change publishes once",
      "check": "TestCodexReplayExitDelivery",
      "surfaces": []
    },
    {
      "id": "history",
      "owner": "01-reconcile",
      "ac": [
        "AC-AGENTS-BACKGROUND-WORK-002.6"
      ],
      "setup": "Persist running shell with output and another active run",
      "action": "Apply exit twice and reload. Try unmatched foreground, different root, successor, silence and missing list",
      "expected": "One failed history record with original output and origin, no active entry for it, no insertion or unrelated settlement. A transient write error recovers, a persistent failure leaves other jobs eligible, and retries preserve concurrent output and successor runs",
      "check": "TestCodexReplayExit",
      "surfaces": []
    }
  ]
}
```

## Verification

Run the named cases above for AC-AGENTS-BACKGROUND-WORK-002.6.
Capture the initial failure and passing output including event counts,
exit status and reloaded rows. Retain the live snapshot and successor checks.

```bash
(cd apps/backend && go test -trimpath -count=1 -v -run '^(TestWireCodexReplayExit|TestCodexReplayExitDelivery|TestCodexReplayExit|TestWireProjectsBackgroundSnapshot|TestBackgroundWorkProjectionReplayAndSuccessor)$' ./internal/agentctl/server/adapter/transport/acpv2 ./internal/orchestrator ./internal/task/service)
```

## Files likely touched

See the scenario inputs for the adapter, streams, orchestrator and task service paths.

## Dependencies

None.

## Risks

A fresh adapter lacks the earlier background list. Test without seeding that map.
Recheck ownership after write conflicts and preserve existing terminal outcomes.

## Parallelism

sequential

## Inputs

[Lifecycle](../../specs/agents/requirements/background-work.md) and
[resume design](../../specs/agents/system-design/acp-v2-preview.md#codex-shell-exits-during-resume).
Reuse the wire resume fixture and existing workload service tests.

## Results

The Verification command ran on the base revision plus the changes identified by the digest. The initial failing wire test is retained alongside the passing run in `red.log`.

The review regression first failed with zero committed updates when a shell write failed. The private evidence includes that run in `fixup-red.log` and the passing run in `fixup.log`.

```json
[
  {
    "id": "wire",
    "attempt": 1,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116",
    "digest": "68c4c9294dab85555aaeaeba251b6e76248503d3f1006c329de90878906bd554",
    "observed": "The initial regression emitted zero updates. After the fix only successful resume emitted a batch, containing failed (-1) and completed (0) exits. Quiet and foreign terminals were excluded.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-exit.tX4FeD/tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-exit.tX4FeD/tests.log": "6aa082341b700dfa85470436e2ee2865eaedffb4e3aa8e170270ea2f51da6c7e"
    },
    "verdict": "pass"
  },
  {
    "id": "delivery",
    "attempt": 1,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116",
    "digest": "68c4c9294dab85555aaeaeba251b6e76248503d3f1006c329de90878906bd554",
    "observed": "Two serialized deliveries through the lifecycle publisher produced one committed update with retained output and exit -1.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-exit.tX4FeD/tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-exit.tX4FeD/tests.log": "6aa082341b700dfa85470436e2ee2865eaedffb4e3aa8e170270ea2f51da6c7e"
    },
    "verdict": "pass"
  },
  {
    "id": "history",
    "attempt": 1,
    "revision": "e26a97c8b120a4639dcf083cc0116c36fa4cb116",
    "digest": "68c4c9294dab85555aaeaeba251b6e76248503d3f1006c329de90878906bd554",
    "observed": "Reload returned a single failed shell with original ownership, output and command. The successor remained running and no foreground job was inserted.",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-exit.tX4FeD/tests.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-exit.tX4FeD/tests.log": "6aa082341b700dfa85470436e2ee2865eaedffb4e3aa8e170270ea2f51da6c7e"
    },
    "verdict": "pass"
  },
  {
    "id": "wire",
    "attempt": 2,
    "resolution": "Reran on the review correction after adding bounded retries, publication logging and CI lint fixes.",
    "revision": "fe48cb359967be651e718abbf04165b96d82ea2d",
    "digest": "bd88e32fe352204ccfc10597408a78e034dd4889d84a9e8dc3c06de9d4640479",
    "observed": "Only successful resume emitted a batch with failed and completed exits. Quiet and foreign terminals were excluded.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-exit.tX4FeD/fixup.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-exit.tX4FeD/fixup.log": "ba44412b488879a4ceab07bf30943afdb5948a0958b13efbf0fba5cfced58bbf"
    }
  },
  {
    "id": "delivery",
    "attempt": 2,
    "resolution": "Reran on the review correction after adding bounded retries, publication logging and CI lint fixes.",
    "revision": "fe48cb359967be651e718abbf04165b96d82ea2d",
    "digest": "bd88e32fe352204ccfc10597408a78e034dd4889d84a9e8dc3c06de9d4640479",
    "observed": "Two serialized deliveries produced one committed update with retained output and exit -1.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-exit.tX4FeD/fixup.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-exit.tX4FeD/fixup.log": "ba44412b488879a4ceab07bf30943afdb5948a0958b13efbf0fba5cfced58bbf"
    }
  },
  {
    "id": "history",
    "attempt": 2,
    "resolution": "Reran on the review correction after adding bounded retries, publication logging and CI lint fixes.",
    "revision": "fe48cb359967be651e718abbf04165b96d82ea2d",
    "digest": "bd88e32fe352204ccfc10597408a78e034dd4889d84a9e8dc3c06de9d4640479",
    "observed": "Transient errors were retried, a persistent error did not stop other jobs, and a stale row revision preserved appended output or skipped a replacement run.",
    "verdict": "pass",
    "evidence": [
      "/root/.cache/kdev-control/runs/codex-exit.tX4FeD/fixup.log"
    ],
    "sha256": {
      "/root/.cache/kdev-control/runs/codex-exit.tX4FeD/fixup.log": "ba44412b488879a4ceab07bf30943afdb5948a0958b13efbf0fba5cfced58bbf"
    }
  }
]
```
