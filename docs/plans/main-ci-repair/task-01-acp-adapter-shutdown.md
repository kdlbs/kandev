---
id: "01-acp-adapter-shutdown"
specification_version: 1
title: ACP adapter shutdown
status: done
wave: 1
depends_on: []
finishes_after: []
plan: plan.md
requirements:
  - REQ-PLATFORM-BOUNDED-SESSION-HISTORY-002
acceptance_criteria:
  - AC-PLATFORM-BOUNDED-SESSION-HISTORY-002.4
  - AC-PLATFORM-BOUNDED-SESSION-HISTORY-002.5
  - AC-PLATFORM-BOUNDED-SESSION-HISTORY-002.6
system_design:
  - ../../specs/platform/system-design/delivery-stream-storage.md
---

# Task 01 ACP adapter shutdown

## Summary

Break the shutdown lock cycle introduced when the OpenCode close flush began
taking `updateEmitMu` before closing update admission. Close the admission
signal under `Adapter.mu`, independent of the emission lock, then stop and
join the existing notification worker and registered senders.

## In scope

- Move the terminal close path outside `updateEmitMu`. Preserve the single
  owner of `updatesCh` closure, cancellation of wakeups and readers, and the
  existing session-cleanup join.
- Capture final buffered OpenCode output under its state lock and offer it
  without blocking once ordinary senders have left. Reuse the existing
  event preparation and payload snapshot behavior. Preserve the existing
  nonblocking OMP retirement path.
- Reuse the existing shutdown, ordering, and backpressure tests. Add a
  focused table case for the distinct OpenCode close path with a pending
  child buffer and a full or available queue.

## Out of scope

Other ACP transports, journal persistence, resumption policy, and process
termination timeouts.

## Acceptance

1. A stalled shell snapshot or direct emitter releases on close. The close
   owner joins the worker and senders, then closes the event channel once.
2. Buffered OpenCode output is offered when space is available. A full
   channel completes teardown without discarding earlier buffered events.
3. Connected consumers still see bounded, ordered shell snapshots and
   terminal events, including the quiet timer and queue barrier paths.

## Scenarios

```json
{
  "version": 1,
  "inputs": [
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_updates.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/shell_snapshot.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_output.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_shell_snapshot_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_close_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_session_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/conversion_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/load_burst_test.go",
    "apps/backend/internal/agentctl/server/adapter/transport/acp/opencode_child_output_test.go",
    ".github/workflows/backend-tests.yml"
  ],
  "scenarios": [
    {
      "id": "shell-shutdown-under-backpressure",
      "ac": [
        "AC-PLATFORM-BOUNDED-SESSION-HISTORY-002.6"
      ],
      "owner": "01-acp-adapter-shutdown",
      "setup": "Leave a timed shell snapshot waiting on a full updates channel. Use the existing synctest fixture.",
      "action": "Close the live adapter with the consumer stalled.",
      "expected": "Close releases the worker and registered senders and preserves existing queued updates through channel closure.",
      "check": "TestShellSnapshotShutdown and the direct-sender shutdown tests under the race detector.",
      "surfaces": [],
      "risk": "high",
      "cadence": "early"
    },
    {
      "id": "opencode-child-close-output",
      "ac": [
        "AC-PLATFORM-BOUNDED-SESSION-HISTORY-002.5",
        "AC-PLATFORM-BOUNDED-SESSION-HISTORY-002.6"
      ],
      "owner": "01-acp-adapter-shutdown",
      "setup": "Buffer a short, unterminated OpenCode child output chunk. Exercise empty and saturated event queues.",
      "action": "Close the adapter and read the channel to closure.",
      "expected": "The unsaturated case emits the child tail once. The saturated case completes and preserves the earlier buffered events.",
      "check": "TestAdapterCloseWithPendingOpenCodeOutput under the race detector.",
      "surfaces": []
    },
    {
      "id": "live-shell-snapshot-order",
      "ac": [
        "AC-PLATFORM-BOUNDED-SESSION-HISTORY-002.4",
        "AC-PLATFORM-BOUNDED-SESSION-HISTORY-002.5"
      ],
      "owner": "01-acp-adapter-shutdown",
      "setup": "Feed shell deltas, quiet periods, and ordered boundary events with a live consumer.",
      "action": "Drain the stream and cross the notification barrier.",
      "expected": "The existing cadence, order, and final output assertions still pass.",
      "check": "TestShellSnapshot family, TestUpdateWorker_FIFOAndDrainOnClose, and the agentctl build.",
      "surfaces": []
    }
  ]
}
```

## Verification

The baseline command below already timed out at `Close` on
`479299fbc793`. Keep that test and the distinct full-queue OpenCode case
as the two red regressions.

```bash
(cd apps/backend && go test -trimpath -run '^TestShellSnapshotShutdown$' -count=1 -timeout=8s ./internal/agentctl/server/adapter/transport/acp)
```

On the candidate run one grouped check. The Backend Tests job will supply
broader shard evidence for the same package and existing shutdown test.

```bash
(cd apps/backend && go test -trimpath -race -count=1 -timeout=90s -run '^(TestShellSnapshot.*|TestAdapterClose.*|TestSendUpdate.*|TestOpenCodeChildOutput.*|TestUpdateWorker_FIFOAndDrainOnClose)$' ./internal/agentctl/server/adapter/transport/acp)
make -C apps/backend build-agentctl
git diff --check
```

## Files likely touched

- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_shell_snapshot_test.go`
- `apps/backend/internal/agentctl/server/adapter/transport/acp/adapter_close_test.go`

## Dependencies

None.

## Risks

Existing emitters can already have registered a send when close starts.
Join their wait group before channel closure. Keep adapter state cleanup
serialized and rely on the current provider lifecycle for restart.

## Results

Baseline TestShellSnapshotShutdown timed out in Close. The new OpenCode test also deadlocked while flushing to a full queue. Both passed in the grouped candidate race run. The agentctl build passed.

```json
[
  {
    "id": "shell-shutdown-under-backpressure",
    "attempt": 1,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd+worktree",
    "digest": "327094d9fc3700d7d7fa05dbcf5d45489cf29bc71f988b00c4c2c2a4dd8732e9",
    "observed": "The existing shell snapshot close test and direct sender tests passed under the race detector.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/acp.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/acp.log": "be2ded9aedb0c6f632f78bff9c59f936bf13d765dbf845d3efc1093281b9d3a8"
    },
    "verdict": "pass"
  },
  {
    "id": "opencode-child-close-output",
    "attempt": 1,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd+worktree",
    "digest": "327094d9fc3700d7d7fa05dbcf5d45489cf29bc71f988b00c4c2c2a4dd8732e9",
    "observed": "Both queue cases passed under the race detector. The full queue case deadlocked before the fix.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/acp.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/acp.log": "be2ded9aedb0c6f632f78bff9c59f936bf13d765dbf845d3efc1093281b9d3a8"
    },
    "verdict": "pass"
  },
  {
    "id": "live-shell-snapshot-order",
    "attempt": 1,
    "revision": "479299fbc793ad4188691ad304f2f09b75e27bdd+worktree",
    "digest": "327094d9fc3700d7d7fa05dbcf5d45489cf29bc71f988b00c4c2c2a4dd8732e9",
    "observed": "Shell snapshot, stream backpressure, and worker FIFO cases passed under the race detector. The agentctl build succeeded.",
    "evidence": [
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/acp.log",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/agentctl-build.log"
    ],
    "sha256": {
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/acp.log": "be2ded9aedb0c6f632f78bff9c59f936bf13d765dbf845d3efc1093281b9d3a8",
      "/home/worker/.cache/kdev-control/runs/main-ci-repair.L7cw6ezE/agentctl-build.log": "b9779440704e9f121c87227c0013835a092d7fe3809c28398f19cc8886ecca50"
    },
    "verdict": "pass"
  }
]
```
